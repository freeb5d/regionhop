package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Runs only with REGIONHOP_LIVE=1 (CI, manual runs): starts each engine for
// real, on its real third-party service, and checks that traffic gets out and
// what the exit IP is. These services are unofficial and can stop working, so
// a failure here means "check that engine", not "the panel is broken".
func TestLiveEngines(t *testing.T) {
	if os.Getenv("REGIONHOP_LIVE") != "1" {
		t.Skip("REGIONHOP_LIVE not set")
	}
	check := func(t *testing.T, addr string, logs *bytes.Buffer) {
		deadline := time.Now().Add(120 * time.Second)
		for !probeReal(addr).OK { // 443: Hola refuses port 80
			if time.Now().After(deadline) {
				t.Fatalf("no traffic through %s after 120s\n--- engine output ---\n%s", addr, logs.String())
			}
			time.Sleep(3 * time.Second)
		}
		ip := fetchExitIP(addr)
		g := probeGoogle(addr)
		t.Logf("works: exit IP %q, latency %d ms, Google/Gemini: %s %s", ip, probeReal(addr).LatencyMs, g.Google, g.Detail)
		if ip == "" {
			t.Errorf("traffic flows but the exit IP could not be read")
		}
		// The dashboard's flag comes from this.
		cc := fetchExitCountry(addr)
		t.Logf("exit country (Cloudflare trace): %q", cc)
		if cc == "" {
			t.Errorf("the exit country could not be read, so the dashboard would show no flag")
		}
	}
	freePort := func() string {
		p, err := freeLoopbackPort()
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("127.0.0.1:%d", p)
	}
	start := func(t *testing.T, bin string, args ...string) *bytes.Buffer {
		var out bytes.Buffer
		cmd := exec.Command(bin, args...)
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
		return &out
	}

	t.Run("opera", func(t *testing.T) {
		bin := os.Getenv("OPERA_BIN")
		if bin == "" {
			t.Skip("OPERA_BIN not set")
		}
		addr := freePort()
		logs := start(t, bin, "-country", "EU", "-bind-address", addr, "-socks-mode", "-verbosity", "30")
		check(t, addr, logs)
	})

	// The same behind an upstream. Without the upstream it must stop working,
	// or it was not using it.
	t.Run("opera-upstream", func(t *testing.T) {
		bin, xray := os.Getenv("OPERA_BIN"), os.Getenv("XRAY_BIN")
		if bin == "" || xray == "" {
			t.Skip("OPERA_BIN or XRAY_BIN not set")
		}
		port, err := freeLoopbackPort()
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		body, _ := json.Marshal(buildXrayConfig(map[string]any{"protocol": "freedom"}, port))
		cfg := filepath.Join(dir, "up.json")
		if err := os.WriteFile(cfg, body, 0o600); err != nil {
			t.Fatal(err)
		}
		up := exec.Command(xray, "run", "-c", cfg)
		if err := up.Start(); err != nil {
			t.Fatal(err)
		}
		defer up.Process.Kill()
		if err := waitPortListening(fmt.Sprintf("127.0.0.1:%d", port), nil, 10*time.Second); err != nil {
			t.Fatal(err)
		}
		old := upstreamSettingsPath
		upstreamSettingsPath = filepath.Join(dir, "upstream.json")
		defer func() { upstreamSettingsPath = old }()
		if err := saveUpstream(upstreamSettings{Mode: upstreamProxy, ProxyURL: fmt.Sprintf("socks5://127.0.0.1:%d", port)}); err != nil {
			t.Fatal(err)
		}
		socks, err := freeLoopbackPort()
		if err != nil {
			t.Fatal(err)
		}
		_, args, err := engineCommand(Tunnel{Name: "op", Engine: engineOpera, Region: "EU", SocksPort: socks})
		if err != nil {
			t.Fatal(err)
		}
		addr := fmt.Sprintf("127.0.0.1:%d", socks)
		check(t, addr, start(t, bin, args...))
		up.Process.Kill()
		up.Wait()
		if probeReal(addr).OK {
			t.Error("still works with the upstream gone: it was not used")
		}
	})

	t.Run("hola", func(t *testing.T) {
		bin := os.Getenv("HOLA_BIN")
		if bin == "" {
			t.Skip("HOLA_BIN not set")
		}
		internal, _ := freeLoopbackPort()
		logs := start(t, bin, holaArgs(Tunnel{Region: "US"}, internal, 0)...)
		addr := freePort()
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		go serveSocksBridge(ln, fmt.Sprintf("127.0.0.1:%d", internal))
		check(t, addr, logs)
	})

	// WARP started the way a location starts it.
	warp := func(t *testing.T) (port int) {
		bin := os.Getenv("XRAY_BIN")
		if bin == "" {
			t.Skip("XRAY_BIN not set")
		}
		old := warpBinary
		warpBinary = bin
		defer func() { warpBinary = old }()
		port, err := freeLoopbackPort()
		if err != nil {
			t.Fatal(err)
		}
		began := time.Now()
		cmd, done, err := startWarp(t.TempDir(), port)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill(); <-done })
		t.Logf("WARP was up after %v", time.Since(began).Round(time.Second/10))
		return port
	}
	for i := 1; i <= 3; i++ {
		t.Run(fmt.Sprintf("warp-%d", i), func(t *testing.T) {
			check(t, fmt.Sprintf("127.0.0.1:%d", warp(t)), new(bytes.Buffer))
		})
	}

	// Hola reached through a WARP account of its own: what "Hola + WARP" runs.
	t.Run("hola-warp", func(t *testing.T) {
		hb := os.Getenv("HOLA_BIN")
		if hb == "" {
			t.Skip("HOLA_BIN not set")
		}
		via := warp(t)
		internal, _ := freeLoopbackPort()
		logs := start(t, hb, holaArgs(Tunnel{Region: "DE"}, internal, via)...)
		addr := freePort()
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		go serveSocksBridge(ln, fmt.Sprintf("127.0.0.1:%d", internal))
		check(t, addr, logs)
	})
}
