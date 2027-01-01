// Package mcp implements the Model Context Protocol endpoint hosted by the
// finmgmt web server.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/aurghya-0/finmgmt/internal/store"
)

// QueryFunc runs fn with a ready store. The server uses it to hold a read
// lock around tool execution while swapping snapshots.
type QueryFunc func(fn func(*store.Store) error) error

// ErrUnknownTool is returned when a client asks for a tool that is not
// registered.
var ErrUnknownTool = errors.New("unknown tool")

// ToolDef is the public tool description returned by tools/list.
type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// Tool is one callable MCP tool.
type Tool struct {
	Def ToolDef
	Run func(st *store.Store, args json.RawMessage) (any, error)
}

// Recorder records a successful write tool as a server operation that
// clients can apply during two-way sync. It may be nil in unit tests.
type Recorder func(kind string, payload any) error

// Registry holds the available tools.
type Registry struct {
	query  QueryFunc
	record Recorder
	tools  []Tool
	byName map[string]Tool
}

// NewRegistry builds the finmgmt read/write tool set.
func NewRegistry(query QueryFunc, record Recorder) *Registry {
	r := &Registry{query: query, record: record, byName: map[string]Tool{}}
	r.registerReadTools()
	r.registerWriteTools()
	return r
}

func (r *Registry) recordOp(kind string, payload any) error {
	if r.record == nil {
		return nil
	}
	return r.record(kind, payload)
}

func (r *Registry) add(def ToolDef, run func(st *store.Store, args json.RawMessage) (any, error)) {
	t := Tool{Def: def, Run: run}
	r.tools = append(r.tools, t)
	r.byName[def.Name] = t
}

// List returns the tool definitions in registration order.
func (r *Registry) List() []ToolDef {
	out := make([]ToolDef, len(r.tools))
	for i, t := range r.tools {
		out[i] = t.Def
	}
	return out
}

// Invoke executes a tool by name. Errors returned by the tool itself are
// returned as errors; unknown names return ErrUnknownTool.
func (r *Registry) Invoke(ctx context.Context, name string, args json.RawMessage) (any, error) {
	tool, ok := r.byName[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownTool, name)
	}
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	var result any
	var toolErr error
	err := r.query(func(st *store.Store) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		result, toolErr = tool.Run(st, args)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if toolErr != nil {
		return nil, toolErr
	}
	return result, nil
}

func objectSchema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func stringProp(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func amountProp(desc string) map[string]any {
	return map[string]any{
		"description": desc,
		"oneOf": []any{
			map[string]any{"type": "string"},
			map[string]any{"type": "number"},
		},
	}
}

func integerProp(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func boolProp(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func stringListProp(desc string) map[string]any {
	return map[string]any{
		"description": desc,
		"oneOf": []any{
			map[string]any{"type": "string"},
			map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
		},
	}
}
