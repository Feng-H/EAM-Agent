package mcpdispatch

import (
	"encoding/json"
	"testing"
)

type stubBackend struct {
	listErr    error
	tools      interface{}
	callResult ToolCallResult
	callErr    error
	calledName string
	calledArgs map[string]interface{}
}

func (b *stubBackend) ListTools() (interface{}, error) { return b.tools, b.listErr }
func (b *stubBackend) CallTool(name string, args map[string]interface{}) (ToolCallResult, error) {
	b.calledName, b.calledArgs = name, args
	return b.callResult, b.callErr
}

func TestDispatch_Initialize(t *testing.T) {
	out, err := Dispatch(&Request{ID: json.RawMessage("1"), Method: "initialize"}, &stubBackend{}, ServerInfo{Name: "eam", Version: "2"})
	if err != nil {
		t.Fatal(err)
	}
	result := out["result"].(map[string]interface{})
	if result["protocolVersion"] != ProtocolVersion {
		t.Errorf("protocolVersion = %v", result["protocolVersion"])
	}
	if out["jsonrpc"] != "2.0" || out["id"] != float64(1) {
		t.Errorf("envelope wrong: %v", out)
	}
}

func TestDispatch_Ping(t *testing.T) {
	out, err := Dispatch(&Request{ID: json.RawMessage("7"), Method: "ping"}, &stubBackend{}, ServerInfo{})
	if err != nil {
		t.Fatal(err)
	}
	if _, has := out["result"]; !has {
		t.Errorf("ping must answer with a result: %v", out)
	}
}

func TestDispatch_ToolsList(t *testing.T) {
	stub := &stubBackend{tools: []map[string]interface{}{{"name": "search_equipment"}}}
	out, err := Dispatch(&Request{ID: json.RawMessage("2"), Method: "tools/list"}, stub, ServerInfo{})
	if err != nil {
		t.Fatal(err)
	}
	tools := out["result"].(map[string]interface{})["tools"].([]interface{})
	if len(tools) != 1 {
		t.Errorf("expected 1 tool, got %d", len(tools))
	}
}

func TestDispatch_ToolsListBackendError(t *testing.T) {
	stub := &stubBackend{listErr: errTest{}}
	out, err := Dispatch(&Request{ID: json.RawMessage("3"), Method: "tools/list"}, stub, ServerInfo{})
	if err != nil {
		t.Fatal(err)
	}
	e := out["error"].(map[string]interface{})
	if e["code"] != float64(CodeInternalError) {
		t.Errorf("expected -32603, got %v", e["code"])
	}
}

func TestDispatch_ToolsCall(t *testing.T) {
	stub := &stubBackend{callResult: TextResult("done")}
	params := json.RawMessage(`{"name":"report_repair","arguments":{"equipment_id":5}}`)
	out, err := Dispatch(&Request{ID: json.RawMessage("4"), Method: "tools/call", Params: params}, stub, ServerInfo{})
	if err != nil {
		t.Fatal(err)
	}
	if stub.calledName != "report_repair" {
		t.Errorf("backend received %q", stub.calledName)
	}
	result := out["result"].(map[string]interface{})
	if result["isError"] != false {
		t.Errorf("expected isError=false, got %v", result["isError"])
	}
}

func TestDispatch_ToolsCallToolFailureIsResult(t *testing.T) {
	stub := &stubBackend{callResult: ErrorResult("boom")}
	params := json.RawMessage(`{"name":"x","arguments":{}}`)
	out, _ := Dispatch(&Request{ID: json.RawMessage("5"), Method: "tools/call", Params: params}, stub, ServerInfo{})
	result := out["result"].(map[string]interface{})
	if result["isError"] != true {
		t.Errorf("tool failure must surface as isError=true result, got %v", out)
	}
	if _, hasErr := out["error"]; hasErr {
		t.Errorf("tool failure must not be a JSON-RPC error: %v", out)
	}
}

func TestDispatch_ToolsCallBadParams(t *testing.T) {
	stub := &stubBackend{}
	out, _ := Dispatch(&Request{ID: json.RawMessage("6"), Method: "tools/call", Params: json.RawMessage(`{"name": 123}`)}, stub, ServerInfo{})
	e := out["error"].(map[string]interface{})
	if e["code"] != float64(CodeInvalidParams) {
		t.Errorf("expected -32602, got %v", e["code"])
	}
}

func TestDispatch_MethodNotFound(t *testing.T) {
	out, _ := Dispatch(&Request{ID: json.RawMessage("8"), Method: "bogus/method"}, &stubBackend{}, ServerInfo{})
	e := out["error"].(map[string]interface{})
	if e["code"] != float64(CodeMethodNotFound) {
		t.Errorf("expected -32601, got %v", e["code"])
	}
}

func TestDispatch_NotificationProducesNothing(t *testing.T) {
	out, err := Dispatch(&Request{Method: "notifications/initialized"}, &stubBackend{}, ServerInfo{})
	if out != nil || err != nil {
		t.Errorf("notifications must not produce a response, got %v / %v", out, err)
	}
}

type errTest struct{}

func (errTest) Error() string { return "stub failure" }
