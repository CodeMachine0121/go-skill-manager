package skill

// SourceKind classifies what a directory holds.
type SourceKind string

// Source kinds a directory can be.
const (
	SourceKindNone        SourceKind = "none"
	SourceKindSingle      SourceKind = "single skill"
	SourceKindCollection  SourceKind = "skill collection"
	SourceKindBundle      SourceKind = "assistant bundle"
	SourceKindMarketplace SourceKind = "bundle marketplace"
)

// Bundle parts that are never taken in, in the order they are reported.
const (
	ExcludedHooks           = "hooks"
	ExcludedToolServers     = "tool-server settings"
	ExcludedHelperAgents    = "helper agents"
	ExcludedLanguageServers = "language-server settings"
	ExcludedOutputStyles    = "output styles"
)

// SearchedLocations describes where an inspection looks for skills, for "nothing found" messages.
var SearchedLocations = []string{
	"SKILL.md at the top level",
	"<folder>/SKILL.md up to three levels deep (for example skills/<name>/SKILL.md)",
	"assistant bundle manifests (.claude-plugin, .codex-plugin, .antigravity-plugin, plugin.json, gemini-extension.json)",
	"bundle marketplaces (.claude-plugin/marketplace.json, .agents/plugins/marketplace.json)",
}

// DiscoveredSkillVo is a skill folder found by an inspection.
type DiscoveredSkillVo struct {
	Name string
	Path string
}

// DiscoveredCommandVo is a slash command found inside a bundle.
type DiscoveredCommandVo struct {
	Bundle  string
	Name    string
	Path    string
	Command CommandDomain
}

// SourceInspectionVo is what a directory was found to contain.
type SourceInspectionVo struct {
	Kind     SourceKind
	Bundle   string
	Skills   []DiscoveredSkillVo
	Commands []DiscoveredCommandVo
	Excluded []string
}

// BundleVo is a plugin found around a skill: its folder and its name.
type BundleVo struct {
	Root string
	Name string
}
