package hub

import "context"

// iRegistryRepository persists what the library remembers.
type iRegistryRepository interface {
	Load(ctx context.Context) (RegistryRecord, error)
	Save(ctx context.Context, record RegistryRecord) error
}
