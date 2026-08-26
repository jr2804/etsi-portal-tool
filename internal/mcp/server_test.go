package mcp

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// runRPC feeds lines to Serve and returns the raw response lines.
func runRPC(t *testing.T, tools []Tool, lines ...string) []string {
	t.Helper()
	var in, out bytes.Buffer
	for _, l := range lines {
		in.WriteString(l + "\n")
	}
	if err := Serve(&in, &out, tools); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	var resps []string
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if l != "" {
			resps = append(resps, l)
		}
	}
	return resps
}

func mustJSON(t *testing.T, s string) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("invalid JSON response %q: %v", s, err)
	}
	return m
}

func testTools() []Tool {
	return []Tool{
		{
			Name:        "echo",
			Description: "echoes args",
			InputSchema: obj(nil),
			Handler: func(args json.RawMessage) (string, error) {
				return "ok:" + string(args), nil
			},
		},
		{
			Name:        "boom",
			Description: "always fails",
			InputSchema: obj(nil),
			Handler: func(json.RawMessage) (string, error) {
				return "", errBoom
			},
		},
	}
}

var errBoom = &rpcError{Code: 1, Message: "boom"} // reuse type; Handler wraps as error

func TestInitialize(t *testing.T) {
	resps := runRPC(t, testTools(),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	r := mustJSON(t, resps[0])
	if r["result"].(map[string]interface{})["protocolVersion"] != "2025-06-18" {
		t.Fatalf("expected echoed protocolVersion, got %v", r)
	}
}

func TestInitializeUnknownVersion(t *testing.T) {
	resps := runRPC(t, testTools(),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	r := mustJSON(t, resps[0])
	if got := r["result"].(map[string]interface{})["protocolVersion"]; got != "2024-11-05" {
		t.Fatalf("expected default protocolVersion, got %v", got)
	}
}

func TestNotificationNoResponse(t *testing.T) {
	resps := runRPC(t, testTools(),
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if len(resps) != 0 {
		t.Fatalf("notification must not produce a response, got %v", resps)
	}
}

func TestToolsList(t *testing.T) {
	resps := runRPC(t, testTools(),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	r := mustJSON(t, resps[1])
	tools := r["result"].(map[string]interface{})["tools"].([]interface{})
	if len(tools) != 2 {
		t.Fatalf("expected 2 tools, got %d", len(tools))
	}
	first := tools[0].(map[string]interface{})
	if _, ok := first["inputSchema"]; !ok {
		t.Fatal("tools/list entries must include inputSchema")
	}
}

func TestToolsCall(t *testing.T) {
	resps := runRPC(t, testTools(),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"x":1}}}`)
	r := mustJSON(t, resps[1])
	res := r["result"].(map[string]interface{})
	if res["isError"] != false {
		t.Fatalf("expected isError false, got %v", res["isError"])
	}
	content := res["content"].([]interface{})[0].(map[string]interface{})
	if content["text"] != `ok:{"x":1}` {
		t.Fatalf("unexpected tool output %v", content["text"])
	}
}

func TestToolsCallHandlerError(t *testing.T) {
	resps := runRPC(t, testTools(),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"boom"}}`)
	r := mustJSON(t, resps[1])
	res := r["result"].(map[string]interface{})
	if res["isError"] != true {
		t.Fatalf("expected isError true, got %v", res)
	}
}

func TestToolsCallBeforeInit(t *testing.T) {
	resps := runRPC(t, testTools(),
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo"}}`)
	r := mustJSON(t, resps[0])
	if r["error"] == nil {
		t.Fatal("expected RPC error for tools/call before initialize")
	}
}

func TestUnknownMethod(t *testing.T) {
	resps := runRPC(t, testTools(),
		`{"jsonrpc":"2.0","id":1,"method":"resources/list"}`)
	r := mustJSON(t, resps[0])
	errObj := r["error"].(map[string]interface{})
	if errObj["code"].(float64) != -32601 {
		t.Fatalf("expected -32601, got %v", errObj["code"])
	}
}

func TestUnknownTool(t *testing.T) {
	resps := runRPC(t, testTools(),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"nope"}}`)
	r := mustJSON(t, resps[1])
	errObj := r["error"].(map[string]interface{})
	if errObj["code"].(float64) != -32602 {
		t.Fatalf("expected -32602, got %v", errObj["code"])
	}
}

func TestObjSchemaRequired(t *testing.T) {
	s := obj(map[string]any{
		"tc": strReq("committee"),
		"n":  prop("integer", false, ""),
	})
	req := s["required"].([]string)
	if len(req) != 1 || req[0] != "tc" {
		t.Fatalf("expected required=[tc], got %v", req)
	}
	tc := s["properties"].(map[string]any)["tc"].(map[string]interface{})
	if _, has := tc["required"]; has {
		t.Fatal("per-property required flag must be hoisted, not left in place")
	}
}

func TestParseArgs(t *testing.T) {
	var a struct{ X int }
	if err := parseArgs(nil, &a); err != nil {
		t.Fatal(err)
	}
	if err := parseArgs(json.RawMessage("null"), &a); err != nil {
		t.Fatal(err)
	}
	if err := parseArgs(json.RawMessage(`{"x":5}`), &a); err != nil || a.X != 5 {
		t.Fatalf("err=%v x=%d", err, a.X)
	}
	if err := parseArgs(json.RawMessage(`{`), &a); err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}
