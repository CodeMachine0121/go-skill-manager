package hub

import (
	"context"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

// chosenPlugin reads what a command acts on: the plugin named with --plugin, or nothing when a skill is named.
// Naming both, or neither, is refused.
func chosenPlugin(ctx context.Context, arguments []string, plugin string, plugins iPluginSkills) (PluginSkillsVo, bool, error) {
	switch {
	case len(arguments) > 0 && plugin != "":
		return PluginSkillsVo{}, false, ErrSkillAndPlugin
	case len(arguments) == 0 && plugin == "":
		return PluginSkillsVo{}, false, ErrNothingNamed
	case plugin == "":
		return PluginSkillsVo{}, false, nil
	}
	skills, err := plugins.SkillsOf(ctx, plugin)
	return skills, err == nil, err
}

// assistantsSubject names assistants as the subject of a sentence, with the verb form that agrees with them:
// "Codex has", "Codex and Antigravity have".
func assistantsSubject(assistants []provider.Assistant, singular, plural string) string {
	names := []string{}
	for _, assistant := range assistants {
		names = append(names, assistant.DisplayName())
	}
	if len(names) == 1 {
		return names[0] + " " + singular
	}
	return strings.Join(names, " and ") + " " + plural
}
