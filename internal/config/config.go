package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	App     AppConfig     `yaml:"app"`
	Proxmox ProxmoxConfig `yaml:"proxmox"`
	Updates UpdatesConfig `yaml:"updates"`
}

type AppConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
	Env  string `yaml:"env"`
}

type ProxmoxConfig struct {
	Enabled      bool   `yaml:"enabled"`
	URL          string `yaml:"url"`
	Token        string `yaml:"token"`
	TokenID      string `yaml:"token_id"`
	TokenSecret  string `yaml:"token_secret"`
	TLSCAFile    string `yaml:"tls_ca_file"`
	PollInterval string `yaml:"poll_interval"`
	Timeout      string `yaml:"timeout"`
}

type UpdatesConfig struct {
	CheckEnabled  bool   `yaml:"check_enabled"`
	CheckInterval string `yaml:"check_interval"`
}

func Load(path string) (*Config, error) {
	cfg := &Config{
		App: AppConfig{Host: "0.0.0.0", Port: 8080, Env: "development"},
		Proxmox: ProxmoxConfig{
			PollInterval: "30s",
			Timeout:      "10s",
		},
		Updates: UpdatesConfig{
			CheckEnabled:  true,
			CheckInterval: "12h",
		},
	}

	if path == "" {
		path = "config.yaml"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file %q: %w", path, err)
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config file %q: %w", path, err)
	}
	if cfg.Proxmox.TLSCAFile != "" && !filepath.IsAbs(cfg.Proxmox.TLSCAFile) {
		configDir, err := filepath.Abs(filepath.Dir(path))
		if err != nil {
			return nil, fmt.Errorf("resolve config directory %q: %w", path, err)
		}
		cfg.Proxmox.TLSCAFile = filepath.Join(configDir, cfg.Proxmox.TLSCAFile)
	}

	for name, value := range map[string]string{
		"proxmox.poll_interval": cfg.Proxmox.PollInterval,
		"proxmox.timeout":       cfg.Proxmox.Timeout,
	} {
		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			return nil, fmt.Errorf("%s must be a positive duration", name)
		}
	}
	if cfg.Updates.CheckEnabled {
		interval, err := time.ParseDuration(cfg.Updates.CheckInterval)
		if err != nil || interval <= 0 {
			return nil, fmt.Errorf("updates.check_interval must be a positive duration when update checks are enabled")
		}
	}
	if cfg.App.Port < 1 || cfg.App.Port > 65535 {
		return nil, fmt.Errorf("app.port must be between 1 and 65535")
	}
	if cfg.Proxmox.Enabled {
		parsed, err := url.ParseRequestURI(cfg.Proxmox.URL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return nil, fmt.Errorf("proxmox.url must be an absolute http or https URL")
		}
		hasTokenID := cfg.Proxmox.TokenID != ""
		hasTokenSecret := cfg.Proxmox.TokenSecret != ""
		if hasTokenID != hasTokenSecret {
			return nil, fmt.Errorf("proxmox.token_id and proxmox.token_secret must both be set")
		}
		if !hasTokenID {
			token := strings.TrimPrefix(cfg.Proxmox.Token, "PVEAPIToken=")
			if !strings.Contains(token, "@") || !strings.Contains(token, "=") {
				return nil, fmt.Errorf("configure proxmox.token_id and proxmox.token_secret, or provide a complete Proxmox API token in proxmox.token")
			}
		}
	}
	return cfg, nil
}

func ParseDuration(value string) (time.Duration, error) {
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q: %w", value, err)
	}
	return duration, nil
}
