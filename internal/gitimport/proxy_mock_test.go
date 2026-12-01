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
func (m *MockGitRepositoryProxy) Clone(ctx context.Context, url, ref, destination string, history bool) (string, error) {
	args := m.Called(ctx, url, ref, destination, history)
	return args.String(0), args.Error(1)
}

// Head records the call and returns the configured commit and error.
func (m *MockGitRepositoryProxy) Head(ctx context.Context, directory string) (string, error) {
	args := m.Called(ctx, directory)
	return args.String(0), args.Error(1)
}
