package hub

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockRegistryRepository is a testify mock of the registry repository.
type MockRegistryRepository struct {
	mock.Mock
}

// Load records the call and returns the configured record.
func (m *MockRegistryRepository) Load(ctx context.Context) (RegistryRecord, error) {
	args := m.Called(ctx)
	return args.Get(0).(RegistryRecord), args.Error(1)
}

// Save records the call and returns the configured error.
func (m *MockRegistryRepository) Save(ctx context.Context, record RegistryRecord) error {
	args := m.Called(ctx, record)
	return args.Error(0)
}
