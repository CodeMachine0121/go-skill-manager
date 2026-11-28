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

// Execute applies every step in order. If one fails, the steps already applied are undone in reverse order.
func (plan *ChangePlanDomain) Execute() error {
	for index, step := range plan.steps {
		if err := step.apply(); err != nil {
			undoErrors := []error{}
			for undoIndex := index - 1; undoIndex >= 0; undoIndex-- {
				if undoErr := plan.steps[undoIndex].undo(); undoErr != nil {
					undoErrors = append(undoErrors, fmt.Errorf("undo %q: %w", plan.steps[undoIndex].describe(), undoErr))
				}
			}
			failure := fmt.Errorf("%q: %w: %w", step.describe(), err, ErrChangeFailed)
			return errors.Join(append([]error{failure}, undoErrors...)...)
		}
	}
	for _, step := range plan.steps {
		if finalizing, ok := step.(finalizingStep); ok {
			finalizing.finalize()
		}
	}
	return nil
}
