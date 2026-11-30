package hub

import (
	"context"

	"github.com/stretchr/testify/mock"
)

type MockPluginSkills struct {
	mock.Mock
}

func (m *MockPluginSkills) SkillsOf(ctx context.Context, name string) (PluginSkillsVo, error) {
	arguments := m.Called(ctx, name)
	return arguments.Get(0).(PluginSkillsVo), arguments.Error(1)
}
