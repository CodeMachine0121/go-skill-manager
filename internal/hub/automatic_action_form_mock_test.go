package hub

import (
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/go-skill-manager/internal/provider"
)

type MockAutomaticActionForm struct {
	mock.Mock
}

func (form *MockAutomaticActionForm) Assistant() provider.Assistant {
	return form.Called().Get(0).(provider.Assistant)
}

func (form *MockAutomaticActionForm) Settings() string {
	return form.Called().String(0)
}

func (form *MockAutomaticActionForm) RunsPlugin(name string) bool {
	return form.Called(name).Bool(0)
}

func (form *MockAutomaticActionForm) Apply(settings []byte, plugin provider.PluginLocationVo, actions []provider.AutomaticActionVo) (provider.AppliedActionsVo, error) {
	arguments := form.Called(settings, plugin, actions)
	return arguments.Get(0).(provider.AppliedActionsVo), arguments.Error(1)
}

func (form *MockAutomaticActionForm) Plugins(settings []byte) ([]string, error) {
	arguments := form.Called(settings)
	return arguments.Get(0).([]string), arguments.Error(1)
}
