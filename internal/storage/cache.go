package storage

import (
	"sync"

	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/internal/model"
)

// Store manages the latest results for all providers.
type Store struct {
	mu     sync.RWMutex
	data   map[string]model.ProviderData
	status map[string]model.Status
}

func NewStore() *Store {
	return &Store{
		data:   make(map[string]model.ProviderData),
		status: make(map[string]model.Status),
	}
}

// Update updates the record for a specific provider.
func (s *Store) Update(name string, data model.ProviderData, status model.Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[name] = data
	s.status[name] = status
}

// Get returns the current data and status for a provider.
func (s *Store) Get(name string) (model.ProviderData, model.Status) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	data, ok := s.data[name]
	status, ok2 := s.status[name]

	if !ok || !ok2 {
		// Return empty structures if not found
		return model.ProviderData{}, model.Status{}
	}
	return data, status
}
