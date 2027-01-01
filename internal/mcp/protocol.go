package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ProtocolVersion is the latest MCP protocol revision this server speaks.
const ProtocolVersion = "2025-06-18"

var supportedVersions = map[string]bool{
	"2024-11-05": true,
	"2025-03-26": true,
	"2025-06-18": true,
}

// RPC serves MCP JSON-RPC requests.
type RPC struct {
	Registry     *Registry
	Name         string
	Version      string
	Instructions string
}

// NewRPC builds an MCP server around a tool registry.
func NewRPC(query QueryFunc, readOnly bool, version string) *RPC {
	instructions := "Tools for querying and managing the user's finmgmt personal finances. Monetary values are decimal strings in major units; see the currency field."
	if readOnly {
		instructions = "Read-only tools for the user's synced finmgmt personal finances. Monetary values are decimal strings in major units; see the currency field."
	}
	if strings.TrimSpace(version) == "" {
		version = "dev"
	}
	return &RPC{
		Registry:     NewRegistry(query, readOnly),
		Name:         "finmgmt",
		Version:      version,
		Instructions: instructions,
	}
}

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func errorResponse(id json.RawMessage, code int, msg string) []byte {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	data, _ := json.Marshal(rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &rpcError{Code: code, Message: msg},
	})
	return data
}

// Handle processes one raw JSON-RPC message. It returns the encoded response
// and whether a response is due (notifications return false).
func (r *RPC) Handle(ctx context.Context, raw []byte) ([]byte, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, false
	}
	var rawObj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawObj); err != nil {
		return errorResponse(nil, -32700, "parse error"), true
	}
	var msg rpcMessage
	if err := json.Unmarshal(raw, &msg); err != nil || msg.JSONRPC != "2.0" || msg.Method == "" {
		var id json.RawMessage
		if m, ok := rawObj["id"]; ok {
			id = m
		}
		return errorResponse(id, -32600, "invalid request"), true
	}
	isNotification := len(msg.ID) == 0
	if isNotification {
		// Notifications expect no response; only initialized is meaningful.
		return nil, false
	}
	switch msg.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(msg.Params, &params)
		version := params.ProtocolVersion
		if !supportedVersions[version] {
			version = ProtocolVersion
		}
		result := map[string]any{
			"protocolVersion": version,
			"capabilities": map[string]any{
				"tools": map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":    r.Name,
				"version": r.Version,
			},
			"instructions": r.Instructions,
		}
		return marshalResponse(msg.ID, result, nil), true
	case "ping":
		return marshalResponse(msg.ID, map[string]any{}, nil), true
	case "tools/list":
		return marshalResponse(msg.ID, map[string]any{"tools": r.Registry.List()}, nil), true
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			return errorResponse(msg.ID, -32602, "invalid params: "+err.Error()), true
		}
		if strings.TrimSpace(params.Name) == "" {
			return errorResponse(msg.ID, -32602, "invalid params: tool name is required"), true
		}
		result, err := r.Registry.Invoke(ctx, params.Name, params.Arguments)
		if errors.Is(err, ErrUnknownTool) {
			return errorResponse(msg.ID, -32602, err.Error()), true
		}
		if err != nil {
			return marshalResponse(msg.ID, toolErrorResult(err), nil), true
		}
		return marshalResponse(msg.ID, toolResult(result), nil), true
	default:
		return errorResponse(msg.ID, -32601, "method not found: "+msg.Method), true
	}
}

func toolResult(v any) map[string]any {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return toolErrorResult(fmt.Errorf("encode tool result: %w", err))
	}
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": string(data)},
		},
	}
}

func toolErrorResult(err error) map[string]any {
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": err.Error()},
		},
		"isError": true,
	}
}

func marshalResponse(id json.RawMessage, result any, rpcErr *rpcError) []byte {
	data, _ := json.Marshal(rpcResponse{JSONRPC: "2.0", ID: id, Result: result, Error: rpcErr})
	return data
}

// HTTPHandler serves MCP over Streamable HTTP (POST with JSON).
func (r *RPC) HTTPHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = w.Write([]byte(`{"error":"use POST for MCP requests"}`))
			return
		}
		body, err := io.ReadAll(io.LimitReader(req.Body, 4<<20))
		if err != nil {
			http.Error(w, "read request: "+err.Error(), http.StatusBadRequest)
			return
		}
		resp, hasResp := r.Handle(req.Context(), body)
		if !hasResp {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(resp)
	})
}

// Serve runs a newline-delimited stdio MCP session until EOF or context
// cancellation.
func (r *RPC) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64<<10), 16<<20)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		resp, hasResp := r.Handle(ctx, line)
		if !hasResp {
			continue
		}
		if _, err := out.Write(append(resp, '\n')); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return nil
}
