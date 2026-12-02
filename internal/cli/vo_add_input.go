package cli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

// AddInputKind is how `skillmgr add` classifies its positional argument.
// The set is closed: unmanaged, path, repository, name.
type AddInputKind string

// Input kinds for `skillmgr add`.
const (
	AddInputUnmanaged  AddInputKind = "unmanaged"
	AddInputPath       AddInputKind = "path"
	AddInputRepository AddInputKind = "repository"
	AddInputName       AddInputKind = "name"
)

// AddInputVo is a classified positional argument to `skillmgr add`.
type AddInputVo struct {
	Kind AddInputKind
	// Value is the absolute path for AddInputPath, the repository reference for AddInputRepository, or the skill
	// name for AddInputName.
	Value string
}

// NewAddInputVo classifies the input passed to `skillmgr add`. A bare word that is a valid skill name stays a
// skill name even when the current folder happens to contain an entry with that name; explicit paths (".", "..",
// "./x", "/x", "~/x") and non-skill-name paths that exist on disk resolve to absolute paths; everything else is a
// repository reference.
func NewAddInputVo(input, home string) AddInputVo {
	if input == "" {
		return AddInputVo{Kind: AddInputUnmanaged}
	}
	if isExplicitPath(input) {
		return AddInputVo{Kind: AddInputPath, Value: absolutePath(input, home)}
	}
	_, nameErr := skill.NewNameVo(input)
	if nameErr != nil {
		if _, err := os.Stat(input); err == nil {
			return AddInputVo{Kind: AddInputPath, Value: absolutePath(input, home)}
		}
		return AddInputVo{Kind: AddInputRepository, Value: input}
	}
	return AddInputVo{Kind: AddInputName, Value: input}
}

func isExplicitPath(input string) bool {
	return input == "~" || strings.HasPrefix(input, "~/") || filepath.IsAbs(input) || strings.HasPrefix(input, ".")
}

func absolutePath(input, home string) string {
	if input == "~" || strings.HasPrefix(input, "~/") {
		return filepath.Join(home, strings.TrimPrefix(input, "~"))
	}
	absolute, _ := filepath.Abs(input)
	return absolute
}
