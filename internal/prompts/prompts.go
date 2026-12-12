package prompts

import (
	"bytes"
	"embed"
	"fmt"
	"strconv"
	"text/template"

	"github.com/ashishk1331/seline-agent/internal/config"
)

//go:embed system.md soul.md compaction.md
var files embed.FS

type PromptBase struct {
	cfg *config.Config
}

func New(cfg *config.Config) *PromptBase {
	return &PromptBase{cfg: cfg}
}

func (p *PromptBase) GetSystemPrompt() string {
	return p.read("system.md") + "\n\n" + p.GetEnvironmentInformation()
}

func (p *PromptBase) GetCompactionPrompt() string {
	return p.read("compaction.md")
}

func (p *PromptBase) GetEnvironmentInformation() string {
	data := map[string]string{
		"MAX_TOKENS":           strconv.Itoa(p.cfg.MaxTokens),
		"MAX_CONTEXT_TOKENS":   strconv.Itoa(p.cfg.MaxContextTokens),
		"COMPACTION_THRESHOLD": fmt.Sprintf("%d%%", int(p.cfg.CompactionThreshold*100+0.5)),
		"WORKSPACE_DIR":        p.cfg.WorkspaceDir,
		"DATE":                 p.cfg.Date,
		"TIME":                 p.cfg.Time,
		"PLATFORM":             p.cfg.Platform,
		"GO_VERSION":           p.cfg.GoVersion,
		"TIMEZONE":             p.cfg.Timezone,
		"LOCALE":               p.cfg.Locale,
		"MAX_TOOL_CALLS":       strconv.Itoa(p.cfg.MaxToolCalls),
	}
	return p.render("soul.md", data)
}

func (p *PromptBase) read(name string) string {
	b, err := files.ReadFile(name)
	if err != nil {

		return ""
	}
	return string(b)
}

func (p *PromptBase) render(name string, data map[string]string) string {
	raw := p.read(name)
	tmpl, err := template.New(name).Option("missingkey=zero").Parse(raw)
	if err != nil {
		return raw
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return raw
	}
	return buf.String()
}
