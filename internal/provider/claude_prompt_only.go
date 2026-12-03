package provider

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/example/app-runner/internal/safeio"
	"github.com/example/app-runner/internal/supervisor"
)

type PromptOnlyClaudeLogin string

const PromptOnlyClaudeLoginLongLived PromptOnlyClaudeLogin = "long_lived"

var claudeLongLivedPromptOnlyEnvironment = []string{
	"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
	"CLAUDE_CODE_DISABLE_AUTO_MEMORY=1",
	"CLAUDE_CODE_DISABLE_CLAUDE_MDS=1",
}

func (c *Claude) BuildPromptOnlySpec(p PromptOnlyParams) (supervisor.Spec, error) {
	if err := validatePromptOnlyParams(p); err != nil {
		return supervisor.Spec{}, err
	}
	if p.ClaudeLogin != "" && p.ClaudeLogin != PromptOnlyClaudeLoginLongLived {
		return supervisor.Spec{}, fmt.Errorf("prompt-only Claude login mode is not supported")
	}
	schema, err := safeio.ReadRegularFile(p.SchemaPath, 64<<10, 0)
	if err != nil {
		return supervisor.Spec{}, fmt.Errorf("read prompt-only output schema: %w", err)
	}
	bin := p.BinaryPath
	if bin == "" {
		bin = "claude"
	}
	emptyMCPPath := filepath.Join(p.ConfigDir, "claude-empty-mcp.json")
	if err := safeio.AtomicWriteFile(p.ConfigDir, "claude-empty-mcp.json", []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		return supervisor.Spec{}, fmt.Errorf("write prompt-only empty MCP config: %w", err)
	}
	args := []string{
		"-p", "--input-format", "text", "--output-format", "json", "--json-schema", string(schema),
		"--tools", "",
	}
	env := allowedEnvironment()
	if p.ClaudeLogin == PromptOnlyClaudeLoginLongLived {
		args = append(args, "--safe-mode", "--setting-sources", "", "--disable-slash-commands")
		env = append(env, claudeLongLivedPromptOnlyEnvironment...)
	} else {
		args = append(args, "--bare")
	}
	args = append(args, "--no-session-persistence", "--model", p.Model,
		"--mcp-config", emptyMCPPath, "--strict-mcp-config")
	return supervisor.Spec{
		Name: "claude-work-intake-proposal-" + p.ExecutionID, Command: bin,
		Args: args, Dir: p.WorkDir, Env: env, Stdin: strings.NewReader(p.Prompt),
	}, nil
}
