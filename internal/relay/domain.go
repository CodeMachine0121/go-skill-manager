package relay

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// ToolFilterDomain is the author's tool filter, a pattern over tool names in the author's words.
type ToolFilterDomain struct {
	pattern *regexp.Regexp
}

// NewToolFilterDomain reads a filter; empty or "*" lets every tool through.
func NewToolFilterDomain(tools string) ToolFilterDomain {
	if tools == "" || tools == "*" {
		return ToolFilterDomain{}
	}
	pattern, err := regexp.Compile("^(?:" + tools + ")$")
	if err != nil {
		pattern = regexp.MustCompile("^" + regexp.QuoteMeta(tools) + "$")
	}
	return ToolFilterDomain{pattern: pattern}
}

// Matches reports whether a tool, in the author's words, passes the filter.
func (filter ToolFilterDomain) Matches(tool string) bool {
	return filter.pattern == nil || filter.pattern.MatchString(tool)
}

// AuthorCallVo is one call in the form the author wrote for, and where to run it.
type AuthorCallVo struct {
	Payload   []byte
	Directory string
}

// AntigravityCallDomain is a call Antigravity makes to an automatic action.
type AntigravityCallDomain struct {
	conversationID string
	cwd            string
	transcriptPath string
	lastUserInput  string
	toolName       string
	toolArguments  map[string]json.RawMessage
}

// File-path arguments Antigravity's file tools may use, in the order they are looked for.
var antigravityPathArguments = []string{"TargetFile", "AbsolutePath", "FilePath", "File", "Path", "file_path", "path"}

// NewAntigravityCallDomain reads Antigravity's call.
func NewAntigravityCallDomain(input []byte) (AntigravityCallDomain, error) {
	var call struct {
		ConversationID string `json:"conversationId"`
		Cwd            string `json:"cwd"`
		TranscriptPath string `json:"transcriptPath"`
		LastUserInput  string `json:"lastUserInput"`
		ToolCall       struct {
			Name string                     `json:"name"`
			Args map[string]json.RawMessage `json:"args"`
		} `json:"toolCall"`
	}
	if err := json.Unmarshal(input, &call); err != nil {
		return AntigravityCallDomain{}, fmt.Errorf("%w: %w", ErrUnreadableCall, err)
	}
	return AntigravityCallDomain{conversationID: call.ConversationID, cwd: call.Cwd, transcriptPath: call.TranscriptPath,
		lastUserInput: call.LastUserInput, toolName: call.ToolCall.Name, toolArguments: call.ToolCall.Args}, nil
}

// ConversationID identifies the conversation, to queue and deliver reported problems.
func (call AntigravityCallDomain) ConversationID() string {
	return call.conversationID
}

// AuthorTool is the called tool in the author's words, or Antigravity's name when there is no equivalent.
func (call AntigravityCallDomain) AuthorTool() string {
	if name, found := provider.AntigravityAuthorToolNames()[call.toolName]; found {
		return name
	}
	return call.toolName
}

// AuthorCall is the call as Claude Code would make it at moment.
func (call AntigravityCallDomain) AuthorCall(moment string) AuthorCallVo {
	payload := map[string]any{
		"session_id": call.conversationID, "transcript_path": call.transcriptPath, "cwd": call.cwd, "hook_event_name": moment,
	}
	if moment == provider.MomentPreToolUse || moment == provider.MomentPostToolUse {
		input := map[string]json.RawMessage{}
		for key, value := range call.toolArguments {
			input[key] = value
		}
		for _, key := range antigravityPathArguments {
			if value, found := call.toolArguments[key]; found {
				var path string
				if json.Unmarshal(value, &path) == nil && path != "" {
					if !filepath.IsAbs(path) && call.cwd != "" {
						path = filepath.Join(call.cwd, path)
					}
					input["file_path"], _ = json.Marshal(path)
					break
				}
			}
		}
		if value, found := call.toolArguments["CommandLine"]; found {
			input["command"] = value
		}
		payload["tool_name"] = call.AuthorTool()
		payload["tool_input"] = input
	}
	if moment == provider.MomentUserPromptSubmit {
		payload["prompt"] = call.lastUserInput
	}
	content, _ := json.Marshal(payload)
	return AuthorCallVo{Payload: content, Directory: call.cwd}
}

// Answer turns the author's result into Antigravity's answer at moment; queued is set when a problem reported
// after a tool must wait for the next reply.
func (call AntigravityCallDomain) Answer(moment string, outcome CommandOutcomeVo) (answer []byte, queued string) {
	reported := strings.TrimSpace(string(outcome.Errors))
	said := strings.TrimSpace(string(outcome.Output))
	blocked := outcome.ExitCode == 2
	switch moment {
	case provider.MomentPostToolUse:
		if blocked && reported != "" {
			return []byte("{}"), reported
		}
	case provider.MomentPreToolUse:
		if blocked {
			return mustJSON(map[string]string{"decision": "deny", "reason": reported}), ""
		}
		return mustJSON(map[string]string{"decision": "ask"}), ""
	case provider.MomentUserPromptSubmit:
		if blocked {
			return mustJSON(map[string]any{"injectSteps": []any{map[string]any{"errorMessage": map[string]string{"userMessage": reported}}},
				"terminationBehavior": "terminate"}), ""
		}
		if said != "" {
			return systemMessage(said), ""
		}
	case provider.MomentSessionStart:
		if said != "" {
			return systemMessage(said), ""
		}
	case provider.MomentStop:
		if blocked {
			return mustJSON(map[string]string{"decision": "continue", "reason": reported}), ""
		}
	}
	return []byte("{}"), ""
}

// CodexCallDomain is a call Codex makes to an automatic action at a tool moment; Codex already speaks Claude Code's
// form except that file edits arrive as one patch.
type CodexCallDomain struct {
	input   map[string]json.RawMessage
	tool    string
	cwd     string
	command string
}

// NewCodexCallDomain reads Codex's call.
func NewCodexCallDomain(input []byte) (CodexCallDomain, error) {
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(input, &fields); err != nil {
		return CodexCallDomain{}, fmt.Errorf("%w: %w", ErrUnreadableCall, err)
	}
	call := CodexCallDomain{input: fields}
	_ = json.Unmarshal(fields["tool_name"], &call.tool)
	_ = json.Unmarshal(fields["cwd"], &call.cwd)
	var toolInput struct {
		Command string `json:"command"`
	}
	_ = json.Unmarshal(fields["tool_input"], &toolInput)
	call.command = toolInput.Command
	return call, nil
}

// AuthorCalls lists the calls the author would get from Claude Code: one per file a patch adds or updates, as Write
// or Edit; any other tool call unchanged. Calls the filter does not let through are left out.
func (call CodexCallDomain) AuthorCalls(filter ToolFilterDomain) []AuthorCallVo {
	if call.tool != "apply_patch" {
		if !filter.Matches(call.tool) {
			return nil
		}
		return []AuthorCallVo{{Payload: mustJSON(call.input), Directory: call.cwd}}
	}
	calls := []AuthorCallVo{}
	for _, line := range strings.Split(call.command, "\n") {
		tool, path := "", ""
		if rest, found := strings.CutPrefix(line, "*** Add File: "); found {
			tool, path = "Write", rest
		} else if rest, found := strings.CutPrefix(line, "*** Update File: "); found {
			tool, path = "Edit", rest
		}
		path = strings.TrimSpace(path)
		if tool == "" || path == "" || !filter.Matches(tool) {
			continue
		}
		if !filepath.IsAbs(path) && call.cwd != "" {
			path = filepath.Join(call.cwd, path)
		}
		fields := map[string]json.RawMessage{}
		for key, value := range call.input {
			fields[key] = value
		}
		fields["tool_name"] = mustJSON(tool)
		fields["tool_input"] = mustJSON(map[string]string{"file_path": path})
		calls = append(calls, AuthorCallVo{Payload: mustJSON(fields), Directory: call.cwd})
	}
	return calls
}

func systemMessage(text string) []byte {
	return mustJSON(map[string]any{"injectSteps": []any{map[string]any{"systemMessage": map[string]string{"systemMessage": text}}}})
}

// mustJSON encodes answers built from strings and decoded JSON, which always encode.
func mustJSON(value any) []byte {
	content, _ := json.Marshal(value)
	return content
}
