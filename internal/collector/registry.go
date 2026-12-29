package collector

import (
	"context"
	"log"
	"time"

	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/internal/model"
	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/internal/storage"
)

// Registry manages the lifecycle of all active providers.
type Registry struct {
	providers map[string]Provider
	store     *storage.Store
}

func NewRegistry(store *storage.Store) *Registry {
	return &Registry{
		providers: make(map[string]Provider),
		store:     store,
	}
}

// Register adds a provider to the registry and starts its polling loop.
func (r *Registry) Register(name string, p Provider, interval time.Duration) {
	r.providers[name] = p
	go r.run_poll_loop(name, p, interval)
}

func (r *Registry) run_poll_loop(name string, p Provider, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	log.Printf("Starting poll loop for %s every %v", name, interval)
	for {
		data, err := p.Collect(context.Background())
		if err != nil {
			log.Printf("Error collecting from %s: %v", name, err)
		}
		r.store.Update(name, data, p.GetStatus())
		<-ticker.C
	}
}

// GetProviderData retrieves data for a specific provider name.
func (r *Registry) GetProviderData(name string) (model.ProviderData, model.Status) {
	return r.store.Get(name)
}
