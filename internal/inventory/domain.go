package inventory

import (
	"os"

	"github.com/CodeMachine0121/skill-manager/internal/hub"
	"github.com/CodeMachine0121/skill-manager/internal/provider"
)

// CellDomain decides one library skill's state for one assistant.
type CellDomain struct {
	assistant     provider.Assistant
	skill         hub.LibrarySkillDto
	statedName    bool
	ownedByItself bool
}

// NewCellDomain describes the cell; ownedByItself means the assistant has its own skill of that name.
func NewCellDomain(assistant provider.Assistant, librarySkill hub.LibrarySkillDto, statedName, ownedByItself bool) CellDomain {
	return CellDomain{assistant: assistant, skill: librarySkill, statedName: statedName, ownedByItself: ownedByItself}
}

// State is available when a connection skillmgr made leads to the skill, broken when it leads nowhere, the
// assistant's own when it has an unrelated skill of that name, unusable when the assistant cannot read the skill,
// and absent otherwise.
func (cell CellDomain) State() State {
	unreadable := cell.assistant.RequiresStatedName() && cell.skill.Kind == hub.KindLinked && !cell.statedName
	for _, connection := range cell.skill.Connections {
		if connection.Assistant != cell.assistant {
			continue
		}
		target, err := os.Readlink(connection.Path)
		if err != nil || target != cell.skill.Path {
			return StateBroken
		}
		if _, err := os.Stat(cell.skill.Path); err != nil {
			return StateBroken
		}
		if unreadable {
			return StateUnusable
		}
		return StateAvailable
	}
	switch {
	case cell.ownedByItself:
		return StateOwn
	case unreadable:
		return StateUnusable
	default:
		return StateAbsent
	}
}
