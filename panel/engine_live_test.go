package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
		for !probeTCP(addr).OK {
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

	// Hola reached through a WARP account of its own: what "Hola + WARP" runs.
	t.Run("hola-warp", func(t *testing.T) {
		hb, xb := os.Getenv("HOLA_BIN"), os.Getenv("XRAY_BIN")
		if hb == "" || xb == "" {
			t.Skip("HOLA_BIN or XRAY_BIN not set")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		acct, err := warpRegister(ctx)
		if err != nil {
			t.Fatalf("registering a WARP account: %v", err)
		}
		registered := acct.Endpoint
		if acct.Endpoint = pickWorkingWarpEndpoint(xb, acct); acct.Endpoint == "" {
			t.Fatal("no WARP endpoint answered")
		}
		t.Logf("WARP endpoint: %s (registered: %s)", acct.Endpoint, registered)
		wAddr := freePort()
		_, ps, _ := net.SplitHostPort(wAddr)
		via, _ := strconv.Atoi(ps)
		body, _ := json.Marshal(warpXrayConfig(acct, via))
		cfg := filepath.Join(t.TempDir(), "warp.json")
		if err := os.WriteFile(cfg, body, 0o600); err != nil {
			t.Fatal(err)
		}
		warpLogs := start(t, xb, "run", "-c", cfg)
		deadline := time.Now().Add(60 * time.Second)
		for {
			if c, err := net.DialTimeout("tcp", wAddr, time.Second); err == nil {
				c.Close()
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("the WARP exit never started\n%s", warpLogs.String())
			}
			time.Sleep(time.Second)
		}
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

	t.Run("warp", func(t *testing.T) {
		bin := os.Getenv("XRAY_BIN")
		if bin == "" {
			t.Skip("XRAY_BIN not set")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		acct, err := warpRegister(ctx)
		if err != nil {
			t.Fatalf("registering a WARP account: %v", err)
		}
		addr := freePort()
		_, portStr, _ := net.SplitHostPort(addr)
		var port int
		fmt.Sscan(portStr, &port)
		body, _ := json.Marshal(warpXrayConfig(acct, port))
		cfg := filepath.Join(t.TempDir(), "warp.json")
		if err := os.WriteFile(cfg, body, 0o600); err != nil {
			t.Fatal(err)
		}
		logs := start(t, bin, "run", "-c", cfg)
		check(t, addr, logs)
	})
}

// The way a location really starts WARP, against the real thing.
func TestLiveWarpStart(t *testing.T) {
	bin := os.Getenv("XRAY_BIN")
	if os.Getenv("REGIONHOP_LIVE") != "1" || bin == "" {
		t.Skip("REGIONHOP_LIVE or XRAY_BIN not set")
	}
	old := warpBinary
	warpBinary = bin
	defer func() { warpBinary = old }()
	for i := 0; i < 5; i++ {
		start := time.Now()
		if err := prepareWarpPort(t.TempDir(), 19053); err != nil {
			t.Fatal(err)
		}
		t.Logf("start %d took %v", i+1, time.Since(start).Round(time.Second/10))
	}
}
