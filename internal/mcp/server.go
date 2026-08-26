// Package mcp implements a minimal MCP (Model Context Protocol) server over
// stdio using newline-delimited JSON-RPC 2.0 — no external dependencies.
//
// Supported methods: initialize, ping, tools/list, tools/call. Notifications
// (e.g. notifications/initialized) are accepted and ignored. Unknown methods
// return JSON-RPC error -32601. All logging goes to stderr; stdout carries
// only protocol traffic.
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// protocolVersions lists MCP protocol versions this server speaks. The
// client's requested version is echoed back when known.
var protocolVersions = map[string]bool{
	"2024-11-05": true,
	"2025-03-26": true,
	"2025-06-18": true,
}

const defaultProtocolVersion = "2024-11-05"

// jsonrpcRequest is a single incoming JSON-RPC request or notification.
type jsonrpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// jsonrpcResponse is a single outgoing JSON-RPC response.
type jsonrpcResponse struct {
	JSONRPC string        `json:"jsonrpc"`
	ID      interface{}   `json:"id,omitempty"`
	Result  interface{}   `json:"result,omitempty"`
	Error   *rpcError     `json:"error,omitempty"`
}

// rpcError is a JSON-RPC error object.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("rpc %d: %s", e.Code, e.Message) }

// Serve runs the MCP server on the given streams until EOF. It returns nil on
// clean shutdown (stdin closed).
func Serve(in io.Reader, out io.Writer, tools []Tool) error {
	serverInfo := map[string]interface{}{
		"name":    "etsi-portal-tool",
		"version": serverVersion,
	}
	initialized := false

	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	encoder := json.NewEncoder(out)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(strings.TrimSpace(string(line))) == 0 {
			continue
		}
		var req jsonrpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			// Malformed input: reply with the reserved null ID.
			_ = encoder.Encode(jsonrpcResponse{
				JSONRPC: "2.0",
				ID:      nil,
				Error:   &rpcError{Code: -32700, Message: "parse error"},
			})
			continue
		}

		// Notifications (no ID) get no response per JSON-RPC 2.0.
		if len(req.ID) == 0 {
			if req.Method == "notifications/initialized" {
				initialized = true
			}
			continue
		}
		var id interface{}
		_ = json.Unmarshal(req.ID, &id)

		resp := jsonrpcResponse{JSONRPC: "2.0", ID: id}
		result, err := handleMethod(&req, tools, serverInfo, &initialized)
		if err != nil {
			resp.Error = err
		} else {
			resp.Result = result
		}
		if err := encoder.Encode(resp); err != nil {
			return fmt.Errorf("writing response: %w", err)
		}
	}
	return scanner.Err()
}

// handleMethod dispatches a request to its MCP method handler.
func handleMethod(req *jsonrpcRequest, tools []Tool, serverInfo map[string]interface{}, initialized *bool) (interface{}, *rpcError) {
	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		version := defaultProtocolVersion
		if protocolVersions[params.ProtocolVersion] {
			version = params.ProtocolVersion
		}
		return map[string]interface{}{
			"protocolVersion": version,
			"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
			"serverInfo":      serverInfo,
		}, nil

	case "ping":
		return map[string]interface{}{}, nil

	case "tools/list":
		list := make([]map[string]interface{}, 0, len(tools))
		for _, t := range tools {
			list = append(list, map[string]interface{}{
				"name":        t.Name,
				"description": t.Description,
				"inputSchema": t.InputSchema,
			})
		}
		return map[string]interface{}{"tools": list}, nil

	case "tools/call":
		if !*initialized {
			return nil, &rpcError{Code: -32002, Message: "server not initialized"}
		}
		return callTool(req.Params, tools)

	default:
		return nil, &rpcError{Code: -32601, Message: fmt.Sprintf("method %q not found", req.Method)}
	}
}

// callTool executes a tools/call request and returns the MCP tool result.
func callTool(params json.RawMessage, tools []Tool) (interface{}, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, &rpcError{Code: -32602, Message: "invalid params: " + err.Error()}
	}
	for _, t := range tools {
		if t.Name != p.Name {
			continue
		}
		text, err := t.Handler(p.Arguments)
		if err != nil {
			return toolResult(err.Error(), true), nil // tool errors are results, not RPC errors
		}
		return toolResult(text, false), nil
	}
	return nil, &rpcError{Code: -32602, Message: fmt.Sprintf("unknown tool %q", p.Name)}
}

// toolResult builds a standard MCP tool-call result.
func toolResult(text string, isErr bool) map[string]interface{} {
	return map[string]interface{}{
		"content": []map[string]interface{}{
			{"type": "text", "text": text},
		},
		"isError": isErr,
	}
}
