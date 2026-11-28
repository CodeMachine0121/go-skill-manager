package inventory

// State is whether one assistant can use one skill.
type State string

// States, with the mark the overview shows for each.
const (
	StateAvailable State = "available"
	StateOwn       State = "own"
	StateAbsent    State = "absent"
	StateUnusable  State = "unusable"
	StateBroken    State = "broken"
)

var marks = map[State]string{
	StateAvailable: "✓",
	StateOwn:       "●",
	StateAbsent:    "·",
	StateUnusable:  "⚠",
	StateBroken:    "✗",
}

// Mark is the one-character symbol for the state.
func (state State) Mark() string {
	return marks[state]
}

// Has reports whether the assistant can use the skill in this state.
func (state State) Has() bool {
	return state == StateAvailable || state == StateOwn
}
