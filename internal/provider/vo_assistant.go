package provider

import (
	"fmt"
	"strings"
)

// Assistant is one of the AI coding assistants skillmgr manages skills for.
type Assistant string

// Supported assistants, in display order.
const (
	Claude      Assistant = "claude"
	Codex       Assistant = "codex"
	Antigravity Assistant = "antigravity"
)

var displayNames = map[Assistant]string{
	Claude:      "Claude Code",
	Codex:       "Codex",
	Antigravity: "Antigravity",
}

// NewAssistant parses an assistant key such as "codex".
func NewAssistant(value string) (Assistant, error) {
	assistant := Assistant(strings.ToLower(strings.TrimSpace(value)))
	if _, found := displayNames[assistant]; !found {
		return "", fmt.Errorf("%q: %w", value, ErrUnknownAssistant)
	}
	return assistant, nil
}

// DisplayName is the product name shown to people.
func (assistant Assistant) DisplayName() string {
	return displayNames[assistant]
}

// RequiresStatedName reports whether the assistant ignores skills whose SKILL.md states no name.
func (assistant Assistant) RequiresStatedName() bool {
	return assistant == Codex
}
