package model

import (
	"time"
)

// Status represents the current health and connection status of a provider.
type Status struct {
	IsOnline        bool          `json:"is_online"`
	LastSuccessful  time.Time     `json:"last_successful_update"`
	LastError       string        `json:"last_error,omitempty"`
	CurrentInterval time.Duration `json:"current_interval"`
}

type Guest struct {
	VMID                int              `json:"vmid"`
	Name                string           `json:"name"`
	Node                string           `json:"node"`
	Type                string           `json:"type"`
	Status              string           `json:"status"`
	CPUUsage            float64          `json:"cpu_usage"`
	CPUCores            int              `json:"cpu_cores"`
	MemoryUsed          int64            `json:"memory_used"`
	MemoryMax           int64            `json:"memory_max"`
	DiskUsed            int64            `json:"disk_used"`
	DiskMax             int64            `json:"disk_max"`
	DiskRead            int64            `json:"disk_read"`
	DiskWrite           int64            `json:"disk_write"`
	NetworkIn           int64            `json:"network_in"`
	NetworkOut          int64            `json:"network_out"`
	SwapUsed            int64            `json:"swap_used"`
	SwapMax             int64            `json:"swap_max"`
	Uptime              int64            `json:"uptime"`
	RootFilesystem      *FilesystemUsage `json:"root_filesystem,omitempty"`
	RootFilesystemError string           `json:"root_filesystem_error,omitempty"`
}

type FilesystemUsage struct {
	UsedBytes  int64 `json:"used_bytes"`
	TotalBytes int64 `json:"total_bytes"`
}

// ProxmoxNode represents the status of a single VM or Container on a Proxmox host.
type ProxmoxNode struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Status      string    `json:"status"` // e.g., "running", "stopped", "paused"
	CPUUsage    float64   `json:"cpu_usage"`
	MemoryUsage float64   `json:"memory_usage"`
	NetUsage    float64   `json:"net_usage"`
	LastUpdate  time.Time `json:"last_update"`
}

// ProviderData is a container for the data returned by any provider.
// We use this to ensure a consistent return type for the internal API.
type ProviderData struct {
	ProviderName string      `json:"provider_name"`
	Status       Status      `json:"status"`
	Data         interface{} `json:"data"`
}
