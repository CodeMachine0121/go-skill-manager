package adoption

// CandidateForm is where a skill that can be taken in currently lives.
type CandidateForm string

// Candidate forms.
const (
	// FormStandalone is a real folder in an assistant's skill folder.
	FormStandalone CandidateForm = "standalone"
	// FormReference is a link in an assistant's skill folder to a folder elsewhere.
	FormReference CandidateForm = "reference"
	// FormBundleInstalled is a skill shipped in a bundle an assistant installed.
	FormBundleInstalled CandidateForm = "bundle"
	// FormFolder is a skill in a folder on the computer the developer pointed at.
	FormFolder CandidateForm = "folder"
	// FormCommand is a slash command in a bundle, which becomes a generated skill.
	FormCommand CandidateForm = "command"
)
