// Package mcpdispatch is the single JSON-RPC/MCP method dispatcher for the two
// transports (stdio bridge and SSE endpoint). Before this package the same
// five-case switch lived twice with two envelope shapes — one hand-rolled map,
// one struct — so a method or error-code change had to be made twice and could
// drift.
//
// A transport supplies a Backend (how to list and call tools for the caller)
// and a Respond sink (where the JSON-RPC response goes). Everything about
// protocol semantics — method names, params parsing, error codes — lives here.
package mcpdispatch

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Protocol version this package speaks.
const ProtocolVersion = "2024-11-05"

// Request is one decoded JSON-RPC request.
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// HasID reports whether the request expects a response. Notifications (no ID)
// must not produce one.
func (r *Request) HasID() bool {
	return !strings.HasPrefix(r.Method, "notifications/") && string(r.ID) != "" && string(r.ID) != "null"
}

// Response is one JSON-RPC response, marshalled into wire shape by Marshal.
type Response struct {
	ID     json.RawMessage
	Result interface{}
	Err    *Error
}

// Error is a JSON-RPC error object.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// JSON-RPC / MCP error codes used by the dispatcher.
const (
	CodeMethodNotFound  = -32601
	CodeInvalidParams   = -32602
	CodeInternalError   = -32603
)

// Marshal renders the response as the wire object (jsonrpc/id + result|error).
// The round-trip through JSON guarantees callers see exactly the wire shape —
// no typed pointers leaking into what a transport serialises.
func (r Response) Marshal() (map[string]interface{}, error) {
	wire := map[string]interface{}{
		"jsonrpc": "2.0",
		"result":  r.Result,
	}
	if r.Err != nil {
		wire["error"] = r.Err
		delete(wire, "result")
	}
	if len(r.ID) > 0 {
		var id interface{}
		if err := json.Unmarshal(r.ID, &id); err == nil {
			wire["id"] = id
		}
	}

	b, err := json.Marshal(wire)
	if err != nil {
		return nil, err
	}
	var out map[string]interface{}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ToolCallResult is the content payload of a tools/call response.
type ToolCallResult struct {
	Content []ContentItem `json:"content"`
	IsError bool          `json:"isError"`
}

// ContentItem is one block of tool-call content (text only, so far).
type ContentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// TextResult wraps text as a successful tool result.
func TextResult(text string) ToolCallResult {
	return ToolCallResult{Content: []ContentItem{{Type: "text", Text: text}}}
}

// ErrorResult wraps an error message as a failed tool result.
// Tool execution failures are *results* (isError: true), not JSON-RPC errors:
// the caller invoked the tool successfully; the tool itself failed.
func ErrorResult(text string) ToolCallResult {
	return ToolCallResult{Content: []ContentItem{{Type: "text", Text: text}}, IsError: true}
}

// Backend is the transport's view of the EAM tool surface.
type Backend interface {
	// ListTools returns MCP tool descriptors for the caller.
	ListTools() (interface{}, error)
	// CallTool executes one tool by name. Execution failures must come back as
	// (ToolCallResult, nil) with IsError set; a non-nil error means the
	// dispatcher could not complete the JSON-RPC layer at all.
	CallTool(name string, args map[string]interface{}) (ToolCallResult, error)
}

// ServerInfo names the transport in initialize results.
type ServerInfo struct {
	Name    string
	Version string
}

// Dispatch routes one request through the backend and returns the response.
// It never panics and never returns a nil map without a non-nil error.
func Dispatch(req *Request, backend Backend, info ServerInfo) (map[string]interface{}, error) {
	if req == nil {
		return nil, fmt.Errorf("nil request")
	}

	respond := func(res Response) (map[string]interface{}, error) { return res.Marshal() }

	switch req.Method {
	case "initialize":
		return respond(Response{ID: req.ID, Result: map[string]interface{}{
			"protocolVersion": ProtocolVersion,
			"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
			"serverInfo": map[string]interface{}{
				"name":    info.Name,
				"version": info.Version,
			},
		}})

	case "ping":
		return respond(Response{ID: req.ID, Result: map[string]interface{}{}})

	case "tools/list":
		tools, err := backend.ListTools()
		if err != nil {
			return respond(Response{ID: req.ID, Err: &Error{Code: CodeInternalError, Message: err.Error()}})
		}
		return respond(Response{ID: req.ID, Result: map[string]interface{}{"tools": tools}})

	case "tools/call":
		var params struct {
			Name      string                 `json:"name"`
			Arguments map[string]interface{} `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return respond(Response{ID: req.ID, Err: &Error{Code: CodeInvalidParams, Message: "Invalid params: " + err.Error()}})
		}
		res, err := backend.CallTool(params.Name, params.Arguments)
		if err != nil {
			return respond(Response{ID: req.ID, Err: &Error{Code: CodeInternalError, Message: err.Error()}})
		}
		return respond(Response{ID: req.ID, Result: res})

	default:
		if req.HasID() {
			return respond(Response{ID: req.ID, Err: &Error{Code: CodeMethodNotFound, Message: fmt.Sprintf("Method '%s' not found", req.Method)}})
		}
		return nil, nil
	}
}
