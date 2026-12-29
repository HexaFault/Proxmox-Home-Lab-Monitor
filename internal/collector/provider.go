package collector

import (
	"context"
	"time"

	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/internal/model"
)

// Provider defines the interface for any monitoring source.
type Provider interface {
	// Configure initializes the provider with specific configuration.
	Configure(enabled bool, url, token, tlsCAFile string, pollInterval, timeout time.Duration) error
	// Collect fetches the latest data from the provider.
	Collect(ctx context.Context) (model.ProviderData, error)
	// GetStatus returns the current status of the provider.
	GetStatus() model.Status
}

// ProxmoxConfig holds specific configuration for the Proxmox provider.
type ProxmoxConfig struct {
	Enabled      bool
	URL          string
	Token        string
	PollInterval time.Duration
	Timeout      time.Duration
}
