package tools

import (
	"context"
	"fmt"
	"os"

	"github.com/ashishk1331/seline-agent/internal/config"
	"github.com/ashishk1331/seline-agent/internal/logging"
)

const defaultMaxChars = 1000

type StatusUpdater interface {
	Update(ctx context.Context, message string) error
}

type ToolFunc func(ctx context.Context, args map[string]any) (string, error)

type Param struct {
	Name        string
	Type        string
	Description string
}

type Tool struct {
	Name          string
	Description   string
	Params        []Param
	Handler       ToolFunc
	MaxChars      int
	StatusMessage string
}

type Registry struct {
	cfg     *config.Config
	status  StatusUpdater
	byName  map[string]Tool
	payload []map[string]any
}

func NewRegistry(cfg *config.Config, status StatusUpdater) *Registry {
	r := &Registry{
		cfg:    cfg,
		status: status,
		byName: make(map[string]Tool),
	}
	r.registerDefaults()
	return r
}

func (r *Registry) registerDefaults() {
	r.registerWeb()
	r.registerFiles()
	r.registerShell()
}

func (r *Registry) Register(t Tool) {
	if t.MaxChars == 0 {
		t.MaxChars = defaultMaxChars
	}
	r.byName[t.Name] = t

	properties := make(map[string]any, len(t.Params))
	required := make([]string, 0, len(t.Params))
	for _, p := range t.Params {
		typ := p.Type
		if typ == "" {
			typ = "string"
		}
		properties[p.Name] = map[string]any{
			"type":        typ,
			"description": p.Description,
		}
		required = append(required, p.Name)
	}

	r.payload = append(r.payload, map[string]any{
		"type": "function",
		"function": map[string]any{
			"name":        t.Name,
			"description": t.Description,
			"parameters": map[string]any{
				"type":       "object",
				"properties": properties,
				"required":   required,
			},
		},
	})
}

func (r *Registry) Payload() []map[string]any {
	return r.payload
}

func (r *Registry) Call(ctx context.Context, name string, args map[string]any) string {
	logging.Log.Info("tool call", "name", name, "args", args)

	tool, ok := r.byName[name]
	if !ok {
		logging.Log.Error("unknown tool requested", "name", name)
		return fmt.Sprintf("Error: unknown tool %q", name)
	}

	if tool.StatusMessage != "" && r.status != nil {
		_ = r.status.Update(ctx, expandArgs(tool.StatusMessage, args))
	}

	result, err := tool.Handler(ctx, args)
	if err != nil {
		logging.Log.Error("tool failed", "name", name, "err", err)
		result = fmt.Sprintf("Error: %v", err)
	}

	if tool.MaxChars > -1 && len(result) > tool.MaxChars {
		result = result[:tool.MaxChars] + "... [truncated]"
	}
	return result
}

func expandArgs(tmpl string, args map[string]any) string {
	return os.Expand(tmpl, func(key string) string {
		if v, ok := args[key]; ok {
			return fmt.Sprintf("%v", v)
		}
		return "$" + key
	})
}

func argString(args map[string]any, key string) string {
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprintf("%v", v)
	}
	return ""
}
