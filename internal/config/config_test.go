package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadValidConfig(t *testing.T) {
	path := writeTempConfig(t, `
devices:
  - host: 192.168.1.1
    name: core-switch
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(cfg.Devices) != 1 {
		t.Fatalf("expected 1 device, got %d", len(cfg.Devices))
	}
	d := cfg.Devices[0]
	if d.Community != "public" || d.Version != "2c" || d.Port != 161 {
		t.Fatalf("defaults not applied: %+v", d)
	}
	if cfg.Update.Repo != "uptriva/snmp-connector" {
		t.Fatalf("expected default update repo, got %q", cfg.Update.Repo)
	}
}

func TestLoadRejectsEmptyDevices(t *testing.T) {
	path := writeTempConfig(t, `
devices: []
`)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for empty device list")
	}
}

func TestLoadRejectsDuplicateHosts(t *testing.T) {
	path := writeTempConfig(t, `
devices:
  - host: 192.168.1.1
  - host: 192.168.1.1
`)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for duplicate host")
	}
}

func TestEnvExpansion(t *testing.T) {
	t.Setenv("SNMP_TEST_COMMUNITY", "expanded-community")
	path := writeTempConfig(t, `
devices:
  - host: 192.168.1.1
    community: "$SNMP_TEST_COMMUNITY"
`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Devices[0].Community != "expanded-community" {
		t.Fatalf("env expansion failed: %q", cfg.Devices[0].Community)
	}
}
