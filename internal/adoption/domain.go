package adoption

import (
	"path/filepath"

	"github.com/CodeMachine0121/go-skill-manager/internal/hub"
	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
	"github.com/CodeMachine0121/go-skill-manager/internal/skill"
)

// CandidateDomain decides how one candidate enters the library.
type CandidateDomain struct {
	candidate CandidateDto
}

// NewCandidateDomain wraps a candidate.
func NewCandidateDomain(candidate CandidateDto) CandidateDomain {
	return CandidateDomain{candidate: candidate}
}

// ToAdmission describes how the candidate is taken in and which assistants get it. A linked skill keeps the
// name its own SKILL.md states, because its files cannot be changed.
//
// A real folder in an assistant is moved into the library and its old place becomes a connection — unless it
// sits in a version-controlled project, where it stays and is linked. A reference is linked to its final folder
// and itself becomes a connection. A bundle skill is copied and not connected to the assistant whose bundle
// already provides it. A folder on the computer is linked. A slash command is generated.
func (domain CandidateDomain) ToAdmission(assistants []provider.Assistant, as string) (hub.AdmissionVo, error) {
	admission, err := domain.placed(assistants, as)
	if err != nil || admission.Placement != hub.PlacementLink {
		return admission, err
	}
	if canonical, err := filepath.EvalSymlinks(admission.Source); err == nil {
		admission.Source = canonical
	}
	if document, err := skill.NewFolderDomain(admission.Source).Document(); err == nil && document.HasStatedName() {
		admission.Name = document.Name()
	}
	return admission, nil
}

func (domain CandidateDomain) placed(assistants []provider.Assistant, as string) (hub.AdmissionVo, error) {
	candidate := domain.candidate
	admission := hub.AdmissionVo{Name: candidate.Name, As: as, Source: candidate.Path, Assistants: assistants}
	switch candidate.Form {
	case FormStandalone:
		// A real folder in an assistant's skill folder always moves into the library, whole: a folder that is a
		// repository of its own keeps its .git and goes on as a project there, and one inside a repository (such as
		// dotfiles) leaves a link behind in that repository. The assistant keeps the skill through that link.
		admission.Origin = hub.OriginVo{Type: hub.OriginAssistant, Assistant: candidate.Assistant, Path: candidate.Path}
		admission.Placement = hub.PlacementMove
		admission.OriginAssistant = candidate.Assistant
		admission.OriginPath = candidate.Path
	case FormReference:
		admission.Placement = hub.PlacementLink
		admission.Source = candidate.Target
		admission.Origin = hub.OriginVo{Type: hub.OriginAssistant, Assistant: candidate.Assistant, Path: candidate.Path}
		admission.OriginAssistant = candidate.Assistant
		admission.OriginPath = candidate.Path
	case FormBundleInstalled:
		admission.Placement = hub.PlacementCopy
		admission.Origin = hub.OriginVo{Type: hub.OriginBundle, Assistant: candidate.Assistant, Path: candidate.Path}
		admission.Assistants = without(assistants, candidate.Assistant)
		if bundle, found := skill.NewFolderDomain(candidate.Path).EnclosingBundle(); found {
			place, err := skill.NewSourceTreeDomain(bundle.Root).PlaceOf(candidate.Path)
			if err != nil {
				return hub.AdmissionVo{}, err
			}
			admission.Origin.Bundle = bundle.Name
			admission.Plugin = &hub.PluginPlacementVo{Folder: bundle.Name, Source: "installed " + string(candidate.Assistant) + " " + bundle.Name,
				Root: bundle.Root, Place: place.Place, SkillFolders: place.SkillFolders, DisplayRoot: bundle.Root}
		}
	case FormFolder:
		admission.Placement = hub.PlacementLink
		admission.Origin = hub.OriginVo{Type: hub.OriginFolder, Path: candidate.Path}
	case FormCommand:
		command, err := skill.NewCommandFileDomain(candidate.Path)
		if err != nil {
			return hub.AdmissionVo{}, err
		}
		document, err := command.ToDocument(candidate.Bundle)
		if err != nil {
			return hub.AdmissionVo{}, err
		}
		admission.Placement = hub.PlacementGenerate
		admission.Content = document.Bytes()
		admission.Origin = hub.OriginVo{Type: hub.OriginCommand, Path: candidate.Path, Bundle: candidate.Bundle, SourceHash: command.Fingerprint()}
	}
	return admission, nil
}

func without(assistants []provider.Assistant, excluded provider.Assistant) []provider.Assistant {
	kept := []provider.Assistant{}
	for _, assistant := range assistants {
		if assistant != excluded {
			kept = append(kept, assistant)
		}
	}
	return kept
}
