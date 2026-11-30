package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ems/backend/internal/mcpdispatch"
)

func TestInitializeThroughSharedDispatch(t *testing.T) {
	backend := &eamBackend{cfg: Config{BaseURL: "http://localhost:8080", Token: "test_token"}, client: &http.Client{}}
	req := mcpdispatch.Request{
		JSONRPC: "2.0",
		ID:      json.RawMessage("1"),
		Method:  "initialize",
	}

	out, err := mcpdispatch.Dispatch(&req, backend, mcpdispatch.ServerInfo{Name: "eam-agent-mcp", Version: "1.0.0"})
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	result, ok := out["result"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected result object, got %v", out)
	}
	if result["protocolVersion"] != mcpdispatch.ProtocolVersion {
		t.Errorf("unexpected protocolVersion: %v", result["protocolVersion"])
	}
}

func TestDispatch_MethodNotFound(t *testing.T) {
	backend := &eamBackend{cfg: Config{}, client: &http.Client{}}
	req := mcpdispatch.Request{JSONRPC: "2.0", ID: json.RawMessage("9"), Method: "no/such"}
	out, err := mcpdispatch.Dispatch(&req, backend, mcpdispatch.ServerInfo{})
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	e, ok := out["error"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected error object, got %v", out)
	}
	if e["code"] != float64(mcpdispatch.CodeMethodNotFound) {
		t.Errorf("expected -32601, got %v", e["code"])
	}
}

func TestFetchEAMToolsWithMock(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/agent/tools" {
			t.Errorf("Unexpected path: %s", r.URL.Path)
		}
		if auth := r.Header.Get("Authorization"); auth != "Bearer valid_token" {
			t.Errorf("Unexpected auth header: %s", auth)
		}

		resp := EAMListToolsResponse{
			Tools: []EAMToolDefinition{
				{
					Name:        "search_equipment",
					Description: "Search equipment by keyword",
					InputSchema: map[string]interface{}{"type": "object"},
				},
			},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer mockServer.Close()

	cfg := Config{
		BaseURL: mockServer.URL,
		Token:   "valid_token",
	}

	tools, err := fetchEAMTools(cfg, http.DefaultClient)
	if err != nil {
		t.Fatalf("fetchEAMTools failed: %v", err)
	}

	if len(tools) != 1 || tools[0].Name != "search_equipment" {
		t.Fatalf("Unexpected tools returned: %+v", tools)
	}
}

func TestCallEAMToolWithMock(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/agent/tools/call" {
			t.Errorf("Unexpected path: %s", r.URL.Path)
		}

		var reqBody map[string]interface{}
		json.NewDecoder(r.Body).Decode(&reqBody)

		if reqBody["name"] != "search_equipment" {
			t.Errorf("Unexpected tool name: %v", reqBody["name"])
		}

		resp := EAMCallToolResponse{
			Content: map[string]interface{}{
				"found": true,
				"name":  "Exposure Machine #3",
			},
			IsError: false,
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer mockServer.Close()

	cfg := Config{
		BaseURL: mockServer.URL,
		Token:   "valid_token",
	}

	res, err := callEAMTool(cfg, http.DefaultClient, "search_equipment", map[string]interface{}{"keyword": "3"})
	if err != nil {
		t.Fatalf("callEAMTool failed: %v", err)
	}

	if res.IsError {
		t.Fatalf("Expected isError = false")
	}

	if len(res.Content) == 0 || res.Content[0].Type != "text" {
		t.Fatalf("Unexpected content format: %+v", res.Content)
	}
}
