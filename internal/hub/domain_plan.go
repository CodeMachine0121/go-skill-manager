package hub

import (
	"errors"
	"fmt"
)

// changeStep is one reversible filesystem or registry change.
type changeStep interface {
	apply() error
	undo() error
	describe() string
	// journal is what the step finds before it starts, enough to roll it back after an interruption.
	journal() JournalStepRecord
}

// finalizingStep has work that may only happen once every step of the plan succeeded.
type finalizingStep interface {
	finalize()
}

// ChangePlanDomain is an ordered list of reversible steps: previewable, and all-or-nothing when executed.
type ChangePlanDomain struct {
	steps []changeStep
}

// Add appends a step.
func (plan *ChangePlanDomain) Add(step changeStep) {
	plan.steps = append(plan.steps, step)
}

// Empty reports whether the plan has no steps.
func (plan *ChangePlanDomain) Empty() bool {
	return len(plan.steps) == 0
}

// Describe lists the steps in human terms.
func (plan *ChangePlanDomain) Describe() []string {
	descriptions := make([]string, 0, len(plan.steps))
	for _, step := range plan.steps {
		if description := step.describe(); description != "" {
			descriptions = append(descriptions, description)
		}
	}
	return descriptions
}

// Execute applies every step in order, writing each down in journal first when one is given. If a step fails, the
// steps already applied are undone in reverse order. Should the process die in between, the journal is left behind
// for the change to be rolled back later.
func (plan *ChangePlanDomain) Execute(journal *ChangeJournalDomain) error {
	for index, step := range plan.steps {
		var err error
		if journal != nil {
			err = journal.Begin(step.journal())
		}
		if err == nil {
			err = step.apply()
		}
		if err != nil {
			undoErrors := []error{}
			for undoIndex := index - 1; undoIndex >= 0; undoIndex-- {
				if undoErr := plan.steps[undoIndex].undo(); undoErr != nil {
					undoErrors = append(undoErrors, fmt.Errorf("undo %q: %w", plan.steps[undoIndex].describe(), undoErr))
				}
			}
			if journal != nil && len(undoErrors) == 0 {
				undoErrors = append(undoErrors, journal.Finish())
			}
			failure := fmt.Errorf("%q: %w: %w", step.describe(), err, ErrChangeFailed)
			return errors.Join(append([]error{failure}, undoErrors...)...)
		}
	}
	if journal != nil {
		if err := journal.Finish(); err != nil {
			return fmt.Errorf("the change was made, but %w; remove %s by hand before changing the library again",
				err, journal.path)
		}
	}
	for _, step := range plan.steps {
		if finalizing, ok := step.(finalizingStep); ok {
			finalizing.finalize()
		}
	}
	return nil
}
