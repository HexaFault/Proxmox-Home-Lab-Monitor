package collector

import (
	"context"
	"time"

	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/internal/model"
)

// MockDockerCollector simulates a Docker API response.
type MockDockerCollector struct {
	enabled bool
}

func (m *MockDockerCollector) Configure(enabled bool, url, token, tlsCAFile string, pollInterval, timeout time.Duration) error {
	m.enabled = enabled
	return nil
}

func (m *MockDockerCollector) Collect(ctx context.Context) (model.ProviderData, error) {
	if !m.enabled {
		return model.ProviderData{}, nil
	}

	// Simulated Docker containers
	return model.ProviderData{
		ProviderName: "Docker",
		Data: []interface{}{
			map[string]string{"Name": "database", "Status": "running"},
			map[string]string{"Name": "web-app", "Status": "running"},
		},
	}, nil
}

func (m *MockDockerCollector) GetStatus() model.Status {
	return model.Status{
		IsOnline:        true,
		LastSuccessful:  time.Now(),
		CurrentInterval: 10 * time.Second,
	}
}
