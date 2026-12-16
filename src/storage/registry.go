package storage

import (
	"fmt"
	"sync"

	"blob/src/config"
)

// DriverFactory creates a StorageDriver from a config.
type DriverFactory func(cfg *config.Config) (StorageDriver, error)

// factories registers available storage drivers by name.
var (
	factoriesMu sync.RWMutex
	factories   = map[string]DriverFactory{
		"filesystem": func(cfg *config.Config) (StorageDriver, error) {
			return NewFilesystemDriver(cfg.ResolveStoragePath()), nil
		},
	}
)

// Register adds a new storage driver to the registry. It is a no-op if the
// name is already registered.
func Register(name string, factory DriverFactory) {
	factoriesMu.Lock()
	defer factoriesMu.Unlock()
	if _, ok := factories[name]; !ok {
		factories[name] = factory
	}
}

// New creates a StorageDriver by name, defaulting to "filesystem".
func New(name string, cfg *config.Config) (StorageDriver, error) {
	if name == "" {
		name = "filesystem"
	}
	factoriesMu.RLock()
	factory, ok := factories[name]
	factoriesMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown storage driver %q", name)
	}
	return factory(cfg)
}
