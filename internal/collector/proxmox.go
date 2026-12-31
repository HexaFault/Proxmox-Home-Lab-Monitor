package collector

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/internal/model"
)

type ProxmoxCollector struct {
	mu           sync.RWMutex
	enabled      bool
	url          string
	token        string
	pollInterval time.Duration
	client       *http.Client
	lastData     model.ProviderData
	status       model.Status
}

const (
	guestAgentRequestTimeout = 3 * time.Second
	guestAgentMaxConcurrency = 8
)

func (p *ProxmoxCollector) Configure(enabled bool, urlStr, token, tlsCAFile string, pollInterval, timeout time.Duration) error {
	p.enabled = enabled
	p.url = strings.TrimRight(urlStr, "/")
	p.token = token
	p.pollInterval = pollInterval
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if tlsCAFile != "" {
		certPEM, err := os.ReadFile(tlsCAFile)
		if err != nil {
			return fmt.Errorf("read Proxmox TLS CA file %q: %w", tlsCAFile, err)
		}
		rootCAs, err := x509.SystemCertPool()
		if err != nil {
			return fmt.Errorf("load system TLS certificates: %w", err)
		}
		if rootCAs == nil {
			rootCAs = x509.NewCertPool()
		}
		if !rootCAs.AppendCertsFromPEM(certPEM) {
			return fmt.Errorf("Proxmox TLS CA file %q contains no valid PEM certificates", tlsCAFile)
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: rootCAs, MinVersion: tls.VersionTLS12}
	}
	p.client = &http.Client{Timeout: timeout, Transport: transport}
	p.status = model.Status{CurrentInterval: pollInterval}
	return nil
}

func (p *ProxmoxCollector) Collect(ctx context.Context) (model.ProviderData, error) {
	p.mu.RLock()
	enabled := p.enabled
	lastData := p.lastData
	p.mu.RUnlock()
	if !enabled {
		return lastData, nil
	}

	endpoint, err := url.Parse(p.url + "/cluster/resources")
	if err != nil {
		p.updateError(err)
		return lastData, fmt.Errorf("invalid Proxmox URL: %w", err)
	}
	query := endpoint.Query()
	query.Set("type", "vm")
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		p.updateError(err)
		return lastData, fmt.Errorf("create Proxmox request: %w", err)
	}
	if p.token != "" {
		token := p.token
		if !strings.HasPrefix(token, "PVEAPIToken=") {
			token = "PVEAPIToken=" + token
		}
		req.Header.Set("Authorization", token)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		p.updateError(err)
		return lastData, fmt.Errorf("request Proxmox cluster resources: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("Proxmox returned HTTP %d", resp.StatusCode)
		p.updateError(err)
		return lastData, err
	}

	var result struct {
		Data []struct {
			VMID       int     `json:"vmid"`
			Name       string  `json:"name"`
			Node       string  `json:"node"`
			Type       string  `json:"type"`
			Status     string  `json:"status"`
			CPU        float64 `json:"cpu"`
			CPUCores   int     `json:"maxcpu"`
			Memory     int64   `json:"mem"`
			MaxMem     int64   `json:"maxmem"`
			Disk       int64   `json:"disk"`
			MaxDisk    int64   `json:"maxdisk"`
			DiskRead   int64   `json:"diskread"`
			DiskWrite  int64   `json:"diskwrite"`
			NetworkIn  int64   `json:"netin"`
			NetworkOut int64   `json:"netout"`
			Swap       int64   `json:"swap"`
			MaxSwap    int64   `json:"maxswap"`
			Uptime     int64   `json:"uptime"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		p.updateError(err)
		return lastData, fmt.Errorf("decode Proxmox response: %w", err)
	}

	guests := make([]model.Guest, 0, len(result.Data))
	for _, guest := range result.Data {
		if guest.Type != "qemu" && guest.Type != "lxc" {
			continue
		}
		guests = append(guests, model.Guest{
			VMID: guest.VMID, Name: guest.Name, Node: guest.Node, Type: guest.Type,
			Status: guest.Status, CPUUsage: guest.CPU, CPUCores: guest.CPUCores,
			MemoryUsed: guest.Memory, MemoryMax: guest.MaxMem,
			DiskUsed: guest.Disk, DiskMax: guest.MaxDisk,
			DiskRead: guest.DiskRead, DiskWrite: guest.DiskWrite,
			NetworkIn: guest.NetworkIn, NetworkOut: guest.NetworkOut,
			SwapUsed: guest.Swap, SwapMax: guest.MaxSwap, Uptime: guest.Uptime,
		})
	}

	var guestAgentWaitGroup sync.WaitGroup
	guestAgentSlots := make(chan struct{}, guestAgentMaxConcurrency)
	for i := range guests {
		if guests[i].Type != "qemu" || guests[i].Status != "running" {
			continue
		}
		guestAgentWaitGroup.Add(1)
		go func(index int) {
			defer guestAgentWaitGroup.Done()
			select {
			case guestAgentSlots <- struct{}{}:
				defer func() { <-guestAgentSlots }()
			case <-ctx.Done():
				guests[index].RootFilesystemError = "Collection canceled"
				return
			}

			filesystem, err := p.collectRootFilesystem(ctx, guests[index].Node, guests[index].VMID)
			if err != nil {
				guests[index].RootFilesystemError = err.Error()
				return
			}
			guests[index].RootFilesystem = filesystem
		}(i)
	}
	guestAgentWaitGroup.Wait()

	now := time.Now()
	status := model.Status{IsOnline: true, LastSuccessful: now, CurrentInterval: p.pollInterval}
	data := model.ProviderData{ProviderName: "Proxmox", Status: status, Data: guests}
	p.mu.Lock()
	p.lastData = data
	p.status = status
	p.mu.Unlock()
	return data, nil
}

func (p *ProxmoxCollector) collectRootFilesystem(ctx context.Context, node string, vmid int) (*model.FilesystemUsage, error) {
	endpoint, err := url.Parse(p.url + "/nodes/" + url.PathEscape(node) + "/qemu/" + strconv.Itoa(vmid) + "/agent/get-fsinfo")
	if err != nil {
		return nil, fmt.Errorf("invalid guest-agent endpoint: %w", err)
	}

	requestCtx, cancel := context.WithTimeout(ctx, guestAgentRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create guest-agent request: %w", err)
	}
	if p.token != "" {
		token := p.token
		if !strings.HasPrefix(token, "PVEAPIToken=") {
			token = "PVEAPIToken=" + token
		}
		req.Header.Set("Authorization", token)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("collection canceled")
		}
		if requestCtx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("guest-agent request timed out")
		}
		return nil, fmt.Errorf("guest-agent request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("guest-agent API returned HTTP %d", resp.StatusCode)
	}

	var result struct {
		Data struct {
			Filesystems []struct {
				Mountpoint string `json:"mountpoint"`
				TotalBytes int64  `json:"total-bytes"`
				UsedBytes  int64  `json:"used-bytes"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("invalid guest-agent filesystem response: %w", err)
	}
	for _, filesystem := range result.Data.Filesystems {
		if filesystem.Mountpoint != "/" {
			continue
		}
		if filesystem.TotalBytes <= 0 || filesystem.UsedBytes < 0 {
			return nil, fmt.Errorf("guest agent returned invalid root filesystem capacity")
		}
		return &model.FilesystemUsage{
			UsedBytes:  filesystem.UsedBytes,
			TotalBytes: filesystem.TotalBytes,
		}, nil
	}
	return nil, fmt.Errorf("guest agent did not report the root filesystem")
}

func (p *ProxmoxCollector) GetStatus() model.Status {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.status
}

func (p *ProxmoxCollector) updateError(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status.IsOnline = false
	p.status.LastError = err.Error()
	p.status.CurrentInterval = p.pollInterval
	if p.lastData.ProviderName != "" {
		p.lastData.Status = p.status
	}
}
