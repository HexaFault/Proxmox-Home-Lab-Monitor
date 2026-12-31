package updatecheck

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCheckReportsNewStableRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q, want GET", r.Method)
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("User-Agent header is required")
		}
		fmt.Fprintln(w, `{"tag_name":"v0.2.0","html_url":"https://github.com/HexaFault/Proxmox-Home-Lab-Monitor/releases/tag/v0.2.0"}`)
	}))
	defer server.Close()

	checker := New("v0.1.1", time.Hour, true)
	checker.client = server.Client()
	checker.latestURL = server.URL
	checker.check(context.Background())

	snapshot := checker.Snapshot()
	if !snapshot.Checked || !snapshot.UpdateAvailable {
		t.Fatalf("unexpected update snapshot: %+v", snapshot)
	}
	if snapshot.LatestVersion != "v0.2.0" || snapshot.Error != "" {
		t.Fatalf("unexpected latest-release data: %+v", snapshot)
	}
}

func TestCheckDoesNotReportSameOrOlderRelease(t *testing.T) {
	for _, latest := range []string{"v0.1.1", "v0.1.0", "v0.0.9"} {
		t.Run(latest, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `{"tag_name":%q,"html_url":"https://github.com/HexaFault/Proxmox-Home-Lab-Monitor/releases/tag/%s"}`, latest, latest)
			}))
			defer server.Close()

			checker := New("v0.1.1", time.Hour, true)
			checker.client = server.Client()
			checker.latestURL = server.URL
			checker.check(context.Background())
			if snapshot := checker.Snapshot(); snapshot.UpdateAvailable || snapshot.Error != "" {
				t.Fatalf("unexpected update snapshot: %+v", snapshot)
			}
		})
	}
}

func TestCheckRejectsNonGitHubReleaseURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, `{"tag_name":"v0.2.0","html_url":"javascript:alert(1)"}`)
	}))
	defer server.Close()

	checker := New("v0.1.1", time.Hour, true)
	checker.client = server.Client()
	checker.latestURL = server.URL
	checker.check(context.Background())

	if snapshot := checker.Snapshot(); snapshot.Error == "" || snapshot.UpdateAvailable {
		t.Fatalf("unexpected update snapshot: %+v", snapshot)
	}
}

func TestDevelopmentBuildCannotClaimUpdateAvailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, `{"tag_name":"v0.2.0","html_url":"https://github.com/HexaFault/Proxmox-Home-Lab-Monitor/releases/tag/v0.2.0"}`)
	}))
	defer server.Close()

	checker := New("dev", time.Hour, true)
	checker.client = server.Client()
	checker.latestURL = server.URL
	checker.check(context.Background())

	snapshot := checker.Snapshot()
	if snapshot.VersionKnown || snapshot.UpdateAvailable || snapshot.LatestVersion != "v0.2.0" {
		t.Fatalf("unexpected dev-build update snapshot: %+v", snapshot)
	}
}

func TestRunRetriesAfterFailureAndClearsErrorOnRecovery(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, `{"tag_name":"v0.2.0","html_url":"https://github.com/HexaFault/Proxmox-Home-Lab-Monitor/releases/tag/v0.2.0"}`)
	}))
	defer server.Close()

	checker := New("v0.1.1", time.Hour, true)
	checker.client = server.Client()
	checker.latestURL = server.URL
	checker.retryInterval = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		checker.Run(ctx)
	}()

	deadline := time.Now().Add(time.Second)
	for {
		snapshot := checker.Snapshot()
		if requests.Load() >= 2 && snapshot.Error == "" && snapshot.UpdateAvailable {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			<-done
			t.Fatalf("checker did not recover from failed request: snapshot=%+v requests=%d", snapshot, requests.Load())
		}
		time.Sleep(time.Millisecond)
	}

	cancel()
	<-done
}
