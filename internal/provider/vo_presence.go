package provider

// PresenceForm is how a skill is present in an assistant's skill directory.
type PresenceForm string

// Presence forms.
const (
	// FormStandalone is a real folder with a SKILL.md.
	FormStandalone PresenceForm = "standalone"
	// FormReference is a symbolic link that resolves to a folder elsewhere.
	FormReference PresenceForm = "reference"
	// FormBroken is a symbolic link whose target no longer exists.
	FormBroken PresenceForm = "broken"
	// FormBundleInstalled is a skill shipped inside an installed bundle.
	FormBundleInstalled PresenceForm = "bundle"
)

// PresenceVo is one skill one assistant can see.
type PresenceVo struct {
	Assistant Assistant
	Name      string
	Path      string
	Form      PresenceForm
	// Target is the resolved folder for FormReference, and the raw link target for FormBroken.
	Target string
	// Link is where a reference points directly, before following further links.
	Link string
}
