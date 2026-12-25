package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLiquidctlStatsNumericAddress(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "liquidctl")
	output := `[
 {"bus":"hidraw","address":42,"description":"ASUS Aura LED Controller","status":[{"key":"ARGB channels","value":1,"unit":null}]},
 {"bus":"usb","address":"/dev/usb/0001","description":"Asetek 690LC (assuming EVGA CLC)","status":[{"key":"Liquid temperature","value":41.5,"unit":"°C"}]}
]`
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncat <<'JSON'\n"+output+"\nJSON\n"), 0755); err != nil {
		t.Fatal(err)
	}

	oldPath := path
	path = script
	defer func() { path = oldPath }()

	stats, err := liquidctl_stats()
	if err != nil {
		t.Fatalf("liquidctl_stats() returned %v", err)
	}
	if len(stats) != 2 {
		t.Fatalf("got %d devices, want 2", len(stats))
	}
	if got := string(stats[0].Address); got != "42" {
		t.Errorf("numeric address = %q, want %q", got, "42")
	}
	if got := deviceName(stats[0].Address); got != "42" {
		t.Errorf("deviceName(numeric) = %q, want %q", got, "42")
	}
	if got := deviceName(stats[1].Address); got != "usb/0001" {
		t.Errorf("deviceName(/dev/usb/0001) = %q, want %q", got, "usb/0001")
	}
	if got := deviceName(deviceAddress("N/A")); got != "N/A" {
		t.Errorf("deviceName(N/A) = %q, want %q", got, "N/A")
	}
}
