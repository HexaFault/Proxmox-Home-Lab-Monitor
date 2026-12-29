package collector

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HexaFault/Proxmox-Home-Lab-Monitor/internal/model"
)

func TestProxmoxCollectorCollectsClusterGuests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api2/json/cluster/resources" || r.URL.Query().Get("type") != "vm" {
			t.Errorf("unexpected request URL: %s", r.URL.String())
		}
		if got := r.Header.Get("Authorization"); got != "PVEAPIToken=monitor@pam!dashboard=secret" {
			t.Errorf("Authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"vmid":101,"name":"web","node":"pve1","type":"qemu","status":"running","cpu":0.25,"maxcpu":2,"mem":512,"maxmem":1024,"disk":256,"maxdisk":2048,"diskread":10,"diskwrite":20,"netin":30,"netout":40,"uptime":3600},{"vmid":102,"name":"cache","node":"pve1","type":"lxc","status":"stopped"},{"type":"storage"}]}`))
	}))
	defer server.Close()

	provider := &ProxmoxCollector{}
	if err := provider.Configure(true, server.URL+"/api2/json", "monitor@pam!dashboard=secret", "", time.Minute, time.Second); err != nil {
		t.Fatal(err)
	}
	data, err := provider.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect() error = %v", err)
	}
	guests, ok := data.Data.([]model.Guest)
	if !ok {
		t.Fatalf("data type = %T, want []model.Guest", data.Data)
	}
	if len(guests) != 2 || guests[0].VMID != 101 || guests[1].Type != "lxc" {
		t.Fatalf("unexpected guests: %+v", guests)
	}
	if !data.Status.IsOnline || data.Status.LastSuccessful.IsZero() {
		t.Fatalf("unexpected collector status: %+v", data.Status)
	}
	if guests[0].DiskUsed != 256 || guests[0].NetworkOut != 40 || guests[0].Uptime != 3600 {
		t.Fatalf("resource metrics not decoded: %+v", guests[0])
	}
}

func TestProxmoxCollectorDiscoversGuestsAddedBetweenPolls(t *testing.T) {
	var polls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if polls.Add(1) == 1 {
			_, _ = w.Write([]byte(`{"data":[{"vmid":101,"type":"qemu","status":"running"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"vmid":101,"type":"qemu","status":"running"},{"vmid":102,"type":"lxc","status":"running"}]}`))
	}))
	defer server.Close()

	provider := &ProxmoxCollector{}
	if err := provider.Configure(true, server.URL, "", "", time.Minute, time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Collect(context.Background()); err != nil {
		t.Fatalf("first Collect() error = %v", err)
	}
	data, err := provider.Collect(context.Background())
	if err != nil {
		t.Fatalf("second Collect() error = %v", err)
	}
	guests, ok := data.Data.([]model.Guest)
	if !ok {
		t.Fatalf("data type = %T, want []model.Guest", data.Data)
	}
	if len(guests) != 2 || guests[1].VMID != 102 {
		t.Fatalf("second poll did not discover new guest: %+v", guests)
	}
}

func TestProxmoxCollectorTrustsConfiguredCACertificate(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"vmid":101,"type":"qemu","status":"running"}]}`))
	}))
	defer server.Close()

	caPath := t.TempDir() + "/proxmox-ca.pem"
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(caPath, caPEM, 0600); err != nil {
		t.Fatal(err)
	}

	provider := &ProxmoxCollector{}
	if err := provider.Configure(true, server.URL, "", caPath, time.Minute, time.Second); err != nil {
		t.Fatalf("Configure() error = %v", err)
	}
	data, err := provider.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect() with configured CA error = %v", err)
	}
	guests, ok := data.Data.([]model.Guest)
	if !ok || len(guests) != 1 || guests[0].VMID != 101 {
		t.Fatalf("unexpected guests: %#v", data.Data)
	}
}
