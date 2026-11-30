package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ems/backend/internal/mcpdispatch"
)

// EAM backend DTOs keep their own wire shape (input_schema snake_case from the
// EAM API, converted to MCP inputSchema on the way out).
type MCPTool struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema interface{} `json:"inputSchema"`
}

type MCPContentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type MCPCallToolResult struct {
	Content []MCPContentItem `json:"content"`
	IsError bool             `json:"isError,omitempty"`
}

// EAM backend DTOs
type EAMToolDefinition struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema interface{} `json:"input_schema"`
}

type EAMListToolsResponse struct {
	Tools []EAMToolDefinition `json:"tools"`
}

type EAMCallToolResponse struct {
	Content interface{} `json:"content"`
	IsError bool        `json:"is_error"`
}

type Config struct {
	BaseURL string
	Token   string
}

func main() {
	baseURL := os.Getenv("EAM_BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}
	baseURL = strings.TrimRight(baseURL, "/")

	token := os.Getenv("EAM_TOKEN")

	cfg := Config{
		BaseURL: baseURL,
		Token:   token,
	}

	scanner := bufio.NewScanner(os.Stdin)
	// Support larger payloads (up to 4MB)
	buf := make([]byte, 1024*1024)
	scanner.Buffer(buf, 4*1024*1024)

	client := &http.Client{
		Timeout: 30 * time.Second,
	}

	backend := &eamBackend{cfg: cfg, client: client}
	info := mcpdispatch.ServerInfo{Name: "eam-agent-mcp", Version: "1.0.0"}

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var req mcpdispatch.Request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			res, _ := mcpdispatch.Response{ID: json.RawMessage("null"), Err: &mcpdispatch.Error{Code: -32700, Message: "Parse error: " + err.Error()}}.Marshal()
			send(res)
			continue
		}

		out, err := mcpdispatch.Dispatch(&req, backend, info)
		if err != nil || out == nil {
			continue // notification or no response needed
		}
		send(out)
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "Error reading stdio: %v\n", err)
	}
}


func fetchEAMTools(cfg Config, client *http.Client) ([]MCPTool, error) {
	if cfg.Token == "" {
		return nil, fmt.Errorf("EAM_TOKEN is required. Please set EAM_TOKEN environment variable")
	}

	reqURL := cfg.BaseURL + "/api/v1/agent/tools"
	httpReq, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+cfg.Token)
	httpReq.Header.Set("Accept", "application/json")

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("connection error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("EAM server returned status %d: %s", resp.StatusCode, string(body))
	}

	var listResp EAMListToolsResponse
	if err := json.NewDecoder(resp.Body).Decode(&listResp); err != nil {
		return nil, fmt.Errorf("failed to decode tools: %w", err)
	}

	var mcpTools []MCPTool
	for _, t := range listResp.Tools {
		mcpTools = append(mcpTools, MCPTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}
	return mcpTools, nil
}

func callEAMTool(cfg Config, client *http.Client, name string, args map[string]interface{}) (*MCPCallToolResult, error) {
	if cfg.Token == "" {
		return nil, fmt.Errorf("EAM_TOKEN is required. Please set EAM_TOKEN environment variable")
	}

	reqBody := map[string]interface{}{
		"name":      name,
		"arguments": args,
	}
	jsonBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	reqURL := cfg.BaseURL + "/api/v1/agent/tools/call"
	httpReq, err := http.NewRequest("POST", reqURL, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+cfg.Token)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("connection error: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return &MCPCallToolResult{
			Content: []MCPContentItem{
				{Type: "text", Text: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(bodyBytes))},
			},
			IsError: true,
		}, nil
	}

	var callResp EAMCallToolResponse
	if err := json.Unmarshal(bodyBytes, &callResp); err != nil {
		return &MCPCallToolResult{
			Content: []MCPContentItem{
				{Type: "text", Text: string(bodyBytes)},
			},
			IsError: false,
		}, nil
	}

	var outputText string
	switch v := callResp.Content.(type) {
	case string:
		outputText = v
	default:
		prettyJSON, err := json.MarshalIndent(v, "", "  ")
		if err == nil {
			outputText = string(prettyJSON)
		} else {
			outputText = fmt.Sprintf("%v", v)
		}
	}

	return &MCPCallToolResult{
		Content: []MCPContentItem{
			{Type: "text", Text: outputText},
		},
		IsError: callResp.IsError,
	}, nil
}



func send(v interface{}) {
	b, err := json.Marshal(v)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error marshaling JSON-RPC: %v\n", err)
		return
	}
	os.Stdout.Write(b)
	os.Stdout.Write([]byte("\n"))
}

// eamBackend adapts the EAM HTTP API to the mcpdispatch.Backend interface.
type eamBackend struct {
	cfg    Config
	client *http.Client
}

func (b *eamBackend) ListTools() (interface{}, error) {
	return fetchEAMTools(b.cfg, b.client)
}

func (b *eamBackend) CallTool(name string, args map[string]interface{}) (mcpdispatch.ToolCallResult, error) {
	res, err := callEAMTool(b.cfg, b.client, name, args)
	if err != nil {
		return mcpdispatch.ToolCallResult{}, err
	}
	items := make([]mcpdispatch.ContentItem, len(res.Content))
	for i, c := range res.Content {
		items[i] = mcpdispatch.ContentItem{Type: c.Type, Text: c.Text}
	}
	return mcpdispatch.ToolCallResult{Content: items, IsError: res.IsError}, nil
}
