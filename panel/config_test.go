package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureRetrySettings(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.json"), []byte(`{"EgressRegion":"NL"}`), 0o600)
	os.WriteFile(filepath.Join(dir, "b.json"), []byte(`{"EstablishTunnelTimeoutSeconds":60}`), 0o600)
	os.WriteFile(filepath.Join(dir, "c.json"), []byte(`{"EstablishTunnelTimeoutSeconds":0,"UpstreamProxyUrl":"socks5://10.0.0.1:1080"}`), 0o600)
	ensureRetrySettings(dir)
	for f, want := range map[string]string{"a.json": "<nil>", "c.json": "3000"} {
		b, _ := os.ReadFile(filepath.Join(dir, f))
		cfg := map[string]any{}
		json.Unmarshal(b, &cfg)
		if got := fmt.Sprint(cfg["FetchRemoteServerListRetryPeriodMilliseconds"]); got != want {
			t.Errorf("%s: retry period %s, want %s", f, got, want)
		}
	}
	for f, want := range map[string]string{"a.json": "0", "b.json": "60"} {
		b, _ := os.ReadFile(filepath.Join(dir, f))
		cfg := map[string]any{}
		json.Unmarshal(b, &cfg)
		if got := fmt.Sprint(cfg["EstablishTunnelTimeoutSeconds"]); got != want {
			t.Errorf("%s: got %s want %s", f, got, want)
		}
	}
}
