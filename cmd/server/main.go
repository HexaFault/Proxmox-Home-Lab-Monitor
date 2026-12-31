package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/internal/collector"
	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/internal/config"
	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/internal/model"
	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/internal/storage"
	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/internal/updatecheck"
	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/web"
)

var version = "dev"

func main() {
	configPath := flag.String("config", "config.yaml", "Path to the YAML configuration file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Load configuration: %v", err)
	}

	store := storage.NewStore()
	registry := collector.NewRegistry(store)
	pollInterval := mustDuration("proxmox.poll_interval", cfg.Proxmox.PollInterval)
	if cfg.Proxmox.Enabled {
		timeout := mustDuration("proxmox.timeout", cfg.Proxmox.Timeout)
		token := cfg.Proxmox.Token
		if cfg.Proxmox.TokenID != "" || cfg.Proxmox.TokenSecret != "" {
			token = cfg.Proxmox.TokenID + "=" + cfg.Proxmox.TokenSecret
		}
		p := &collector.ProxmoxCollector{}
		if err := p.Configure(true, cfg.Proxmox.URL, token, cfg.Proxmox.TLSCAFile, pollInterval, timeout); err != nil {
			log.Fatalf("Configure Proxmox collector: %v", err)
		}
		registry.Register("proxmox", p, pollInterval)
	}

	var updateInterval time.Duration
	if cfg.Updates.CheckEnabled {
		updateInterval = mustDuration("updates.check_interval", cfg.Updates.CheckInterval)
	}
	updateChecker := updatecheck.New(version, updateInterval, cfg.Updates.CheckEnabled)
	if cfg.Updates.CheckEnabled {
		go updateChecker.Run(context.Background())
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/guests", func(w http.ResponseWriter, _ *http.Request) {
		data, status := registry.GetProviderData("proxmox")
		if !cfg.Proxmox.Enabled {
			status.LastError = "Proxmox integration is disabled in config.yaml"
			status.CurrentInterval = pollInterval
		}
		guests := data.Data
		if guests == nil {
			guests = []model.Guest{}
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"data": guests, "status": status, "refresh_interval_ms": pollInterval.Milliseconds(),
		})
	})
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, _ *http.Request) {
		_, status := registry.GetProviderData("proxmox")
		if !cfg.Proxmox.Enabled {
			status.LastError = "Proxmox integration is disabled in config.yaml"
			status.CurrentInterval = pollInterval
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"proxmox_enabled":  cfg.Proxmox.Enabled,
			"proxmox":          status,
			"refresh_interval": pollInterval.String(),
		})
	})
	mux.HandleFunc("GET /api/v1/updates", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, updateChecker.Snapshot())
	})

	static := http.FileServer(http.FS(web.Assets))
	mux.Handle("/", static)

	server := &http.Server{
		Addr:              fmt.Sprintf("%s:%d", cfg.App.Host, cfg.App.Port),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Homelab Monitor listening on %s", server.Addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server failed: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("Write JSON response: %v", err)
	}
}

func mustDuration(name, value string) time.Duration {
	duration, err := config.ParseDuration(value)
	if err != nil {
		log.Fatalf("Invalid %s: %v", name, err)
	}
	return duration
}
