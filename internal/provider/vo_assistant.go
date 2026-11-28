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

// NewAssistants parses a list such as ["claude", "codex"]; "all" stands for every assistant. Duplicates are dropped.
func NewAssistants(values []string) ([]Assistant, error) {
	assistants := []Assistant{}
	seen := map[Assistant]bool{}
	for _, value := range values {
		parsed := []Assistant{}
		if strings.EqualFold(strings.TrimSpace(value), "all") {
			parsed = []Assistant{Claude, Codex, Antigravity}
		} else {
			assistant, err := NewAssistant(value)
			if err != nil {
				return nil, err
			}
			parsed = append(parsed, assistant)
		}
		for _, assistant := range parsed {
			if !seen[assistant] {
				seen[assistant] = true
				assistants = append(assistants, assistant)
			}
		}
	}
	return assistants, nil
}

// DisplayName is the product name shown to people.
func (assistant Assistant) DisplayName() string {
	return displayNames[assistant]
}

// RequiresStatedName reports whether the assistant ignores skills whose SKILL.md states no name.
func (assistant Assistant) RequiresStatedName() bool {
	return assistant == Codex
}
