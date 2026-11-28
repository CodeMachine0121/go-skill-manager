package terminal

import "github.com/CodeMachine0121/go-skill-manager/internal/provider"

// ChooseAssistants asks which assistants to use, with preselected ones ticked. Without a person the
// preselection is returned.
func (prompter *Prompter) ChooseAssistants(question string, assistants, preselected []provider.Assistant) ([]provider.Assistant, error) {
	names := make([]string, len(assistants))
	ticked := make([]bool, len(assistants))
	for index, assistant := range assistants {
		names[index] = assistant.DisplayName()
		for _, chosen := range preselected {
			ticked[index] = ticked[index] || chosen == assistant
		}
	}
	answer, err := prompter.MultiSelect(question, names, ticked)
	if err != nil {
		return nil, err
	}
	chosen := []provider.Assistant{}
	for index, assistant := range assistants {
		if answer[index] {
			chosen = append(chosen, assistant)
		}
	}
	return chosen, nil
}
