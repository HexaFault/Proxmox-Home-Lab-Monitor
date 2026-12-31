package updatecheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const latestReleaseURL = "https://api.github.com/repos/HexaFault/Proxmox-Home-Lab-Monitor/releases/latest"
const requestTimeout = 8 * time.Second
const retryInterval = 5 * time.Minute

var stableVersionPattern = regexp.MustCompile(`^v?([0-9]+)\.([0-9]+)\.([0-9]+)$`)

type Snapshot struct {
	Enabled         bool       `json:"enabled"`
	Checked         bool       `json:"checked"`
	CurrentVersion  string     `json:"current_version"`
	VersionKnown    bool       `json:"version_known"`
	LatestVersion   string     `json:"latest_version,omitempty"`
	UpdateAvailable bool       `json:"update_available"`
	ReleaseURL      string     `json:"release_url,omitempty"`
	CheckedAt       *time.Time `json:"checked_at,omitempty"`
	Error           string     `json:"error,omitempty"`
}

type Checker struct {
	currentVersion string
	interval       time.Duration
	retryInterval  time.Duration
	client         *http.Client
	latestURL      string
	mu             sync.RWMutex
	snapshot       Snapshot
}

func New(currentVersion string, interval time.Duration, enabled bool) *Checker {
	if interval <= 0 {
		interval = 12 * time.Hour
	}
	_, versionErr := parseVersion(currentVersion)
	return &Checker{
		currentVersion: currentVersion,
		interval:       interval,
		retryInterval:  retryInterval,
		client:         &http.Client{Timeout: requestTimeout},
		latestURL:      latestReleaseURL,
		snapshot: Snapshot{
			Enabled:        enabled,
			CurrentVersion: currentVersion,
			VersionKnown:   versionErr == nil,
		},
	}
}

func (c *Checker) Run(ctx context.Context) {
	if !c.snapshot.Enabled {
		return
	}

	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			nextInterval := c.interval
			if !c.check(ctx) {
				nextInterval = c.retryInterval
			}
			timer.Reset(nextInterval)
		}
	}
}

func (c *Checker) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snapshot
}

func (c *Checker) check(ctx context.Context) bool {
	requestCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, c.latestURL, nil)
	if err != nil {
		c.setError(err)
		return false
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "homelab-monitor-update-check")

	resp, err := c.client.Do(req)
	if err != nil {
		c.setError(err)
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		c.setError(fmt.Errorf("GitHub release API returned HTTP %d", resp.StatusCode))
		return false
	}

	var release struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release); err != nil {
		c.setError(fmt.Errorf("decode GitHub release response: %w", err))
		return false
	}
	latestVersion, err := parseVersion(release.TagName)
	if err != nil {
		c.setError(fmt.Errorf("GitHub returned an unsupported release tag %q", release.TagName))
		return false
	}
	releaseURL, err := url.Parse(release.HTMLURL)
	if err != nil || releaseURL.Scheme != "https" || releaseURL.Host != "github.com" ||
		!strings.HasPrefix(releaseURL.Path, "/HexaFault/Proxmox-Home-Lab-Monitor/releases/") {
		c.setError(fmt.Errorf("GitHub returned an invalid release URL"))
		return false
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	currentVersion, currentErr := parseVersion(c.currentVersion)
	c.snapshot.Checked = true
	checkedAt := time.Now()
	c.snapshot.CheckedAt = &checkedAt
	c.snapshot.LatestVersion = release.TagName
	c.snapshot.ReleaseURL = release.HTMLURL
	c.snapshot.Error = ""
	c.snapshot.UpdateAvailable = currentErr == nil && compare(latestVersion, currentVersion) > 0
	return true
}

func (c *Checker) setError(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.snapshot.Checked = true
	checkedAt := time.Now()
	c.snapshot.CheckedAt = &checkedAt
	c.snapshot.Error = err.Error()
}

type version struct {
	major int64
	minor int64
	patch int64
}

func parseVersion(value string) (version, error) {
	matches := stableVersionPattern.FindStringSubmatch(strings.TrimSpace(value))
	if matches == nil {
		return version{}, fmt.Errorf("unsupported version %q", value)
	}
	parts := make([]int64, 3)
	for i := range parts {
		part, err := strconv.ParseInt(matches[i+1], 10, 64)
		if err != nil {
			return version{}, fmt.Errorf("invalid version %q: %w", value, err)
		}
		parts[i] = part
	}
	return version{major: parts[0], minor: parts[1], patch: parts[2]}, nil
}

func compare(a, b version) int {
	if a.major != b.major {
		if a.major > b.major {
			return 1
		}
		return -1
	}
	if a.minor != b.minor {
		if a.minor > b.minor {
			return 1
		}
		return -1
	}
	if a.patch != b.patch {
		if a.patch > b.patch {
			return 1
		}
		return -1
	}
	return 0
}
