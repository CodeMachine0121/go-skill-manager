package provider

// AssistantProfileVo describes where one assistant keeps skills.
type AssistantProfileVo struct {
	Assistant Assistant
	// WriteDirectory is where skillmgr places connections for this assistant.
	WriteDirectory string
	// ReadDirectories are further places the assistant reads skills from; skillmgr only reads them.
	ReadDirectories []string
	// BundleRoots are where the assistant installs bundles (plugins).
	BundleRoots []string
}

// SkillDirectories returns the write directory followed by the read directories.
func (profile AssistantProfileVo) SkillDirectories() []string {
	return append([]string{profile.WriteDirectory}, profile.ReadDirectories...)
}
