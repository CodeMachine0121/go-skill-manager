package gitimport

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockGitRepositoryProxy is a testify mock of the git proxy.
type MockGitRepositoryProxy struct {
	mock.Mock
}

// Clone records the call and returns the configured commit and error.
func (m *MockGitRepositoryProxy) Clone(ctx context.Context, url, ref, destination string) (string, error) {
	args := m.Called(ctx, url, ref, destination)
	return args.String(0), args.Error(1)
}
