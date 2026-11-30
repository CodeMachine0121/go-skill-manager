package relay

import (
	"context"

	"github.com/stretchr/testify/mock"
)

type MockCommandProxy struct {
	mock.Mock
}

func (proxy *MockCommandProxy) Run(ctx context.Context, command CommandVo) (CommandOutcomeVo, error) {
	arguments := proxy.Called(ctx, command)
	return arguments.Get(0).(CommandOutcomeVo), arguments.Error(1)
}
