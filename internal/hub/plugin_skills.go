package hub

import "context"

// iPluginSkills names the skills of a plugin of the library, for commands that act on a whole plugin.
type iPluginSkills interface {
	// SkillsOf refuses a name no plugin has (ErrUnknownPlugin) or several have (ErrAmbiguousPlugin).
	SkillsOf(ctx context.Context, name string) (PluginSkillsVo, error)
}
