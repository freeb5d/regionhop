package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeHTTPProxy is a plain HTTP CONNECT proxy like hola-proxy's local listener:
// it records the CONNECT lines and tunnels to the target given in `route`
// (host:port asked for -> real address), or answers with `status` otherwise.
func fakeHTTPProxy(t *testing.T, route map[string]string, status string) (addr string, connects func() []string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var seen []string
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				br := bufio.NewReader(c)
				line, err := br.ReadString('\n')
				if err != nil {
					return
				}
				for { // the rest of the request head
					l, err := br.ReadString('\n')
					if err != nil || l == "\r\n" {
						break
					}
				}
				mu.Lock()
				seen = append(seen, strings.TrimSpace(line))
				mu.Unlock()
				target := strings.Fields(line)[1]
				real, ok := route[target]
				if status != "" || !ok {
					if status == "" {
						status = "502 Bad Gateway"
					}
					fmt.Fprintf(c, "HTTP/1.1 %s\r\n\r\n", status)
					return
				}
				up, err := net.Dial("tcp", real)
				if err != nil {
					fmt.Fprint(c, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
					return
				}
				defer up.Close()
				fmt.Fprint(c, "HTTP/1.1 200 Connection established\r\n\r\n")
				go io.Copy(up, br)
				io.Copy(c, up)
			}()
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return ln.Addr().String(), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}

func startBridge(t *testing.T, httpProxy string) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go serveSocksBridge(ln, httpProxy)
	t.Cleanup(func() { ln.Close() })
	return ln.Addr().String()
}

// A SOCKS5 client (the same one the panel's probes use) goes through the
// bridge, and the HTTP proxy behind it sees a CONNECT for the right target.
func TestSocksBridgeTunnelsThroughHTTPConnect(t *testing.T) {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "hello from the far side") }))
	defer web.Close()
	web443 := web.Listener.Addr().String()
	proxy, connects := fakeHTTPProxy(t, map[string]string{"example.com:80": web443, "example.com:443": web443}, "")
	socks := startBridge(t, proxy)

	conn, err := socks5Connect(context.Background(), socks, "example.com", 80)
	if err != nil {
		t.Fatalf("socks5Connect: %v", err)
	}
	defer conn.Close()
	fmt.Fprint(conn, "GET / HTTP/1.0\r\nHost: example.com\r\n\r\n")
	body, _ := io.ReadAll(conn)
	if !strings.Contains(string(body), "hello from the far side") {
		t.Fatalf("answer: %q", body)
	}
	got := connects()
	if len(got) != 1 || got[0] != "CONNECT example.com:80 HTTP/1.1" { // (the probe below adds a second)
		t.Fatalf("the proxy saw %v", got)
	}

	// The probes work through it too (they connect to example.com:80).
	if r := probeTCP(socks); !r.OK {
		t.Errorf("probeTCP through the bridge: %+v", r)
	}
}

func TestSocksBridgeRefusals(t *testing.T) {
	// The HTTP proxy refuses the CONNECT: the SOCKS client must see a failure.
	proxy, _ := fakeHTTPProxy(t, nil, "403 Forbidden")
	if _, err := socks5Connect(context.Background(), startBridge(t, proxy), "example.com", 80); err == nil {
		t.Error("a refused CONNECT must fail the SOCKS connection")
	}
	// The HTTP proxy is down.
	if _, err := socks5Connect(context.Background(), startBridge(t, "127.0.0.1:1"), "example.com", 80); err == nil {
		t.Error("a dead upstream must fail the SOCKS connection")
	}
	// A host that could break the CONNECT line is refused before anything is sent.
	proxy2, connects := fakeHTTPProxy(t, map[string]string{}, "")
	socks := startBridge(t, proxy2)
	if _, err := socks5Connect(context.Background(), socks, "evil.com HTTP/1.1\r\nX: y", 80); err == nil {
		t.Error("a host with spaces/newlines must be refused")
	}
	if n := len(connects()); n != 0 {
		t.Errorf("the HTTP proxy was reached %d times for an invalid host", n)
	}
}

func TestValidBridgeHost(t *testing.T) {
	for h, want := range map[string]bool{
		"example.com": true, "a-b_c.example.org": true, "1.2.3.4": true, "2606:4700::1111": true,
		"": false, "a b": false, "a\r\nb": false, "a/b": false, strings.Repeat("a", 254): false,
	} {
		if validBridgeHost(h) != want {
			t.Errorf("validBridgeHost(%q) = %v", h, !want)
		}
	}
}

func TestHolaArgsAndRegions(t *testing.T) {
	tun := Tunnel{Name: "h1", Engine: "hola", Region: "GB", SocksPort: 19070}
	got := strings.Join(holaArgs(tun, 45678, 0), " ")
	if got != "-country gb -bind-address 127.0.0.1:45678 -proxy-type direct" {
		t.Errorf("args: %s", got)
	}
	// Behind an Opera exit: everything hola-proxy does goes out through it.
	got = strings.Join(holaArgs(tun, 45678, 30001), " ")
	if got != "-country gb -bind-address 127.0.0.1:45678 -proxy-type direct -proxy socks5h://127.0.0.1:30001" {
		t.Errorf("args via Opera: %s", got)
	}
	if !engineRegionOK("hola", "GB") || !engineRegionOK("hola", "MX") || engineRegionOK("hola", "XX") || engineRegionOK("hola", "") {
		t.Error("hola regions")
	}
	if engineRegionLabel("hola", "GB") != "United Kingdom" {
		t.Error("hola label")
	}
	if err := validateLocation(Tunnel{Name: "h1", Engine: "hola", Region: "GB", SocksPort: 19070}); err != nil {
		t.Error(err)
	}
	if err := validateLocation(Tunnel{Name: "h1", Engine: "hola", Region: "", SocksPort: 19070}); err == nil {
		t.Error("hola needs a country")
	}
}

// The lines below are from a real server whose Hola session had been refused.
const holaBadSessionLog = `PROXY   : 2026/12/18 15:30:52 handler.go:104: INFO     Request: 127.0.0.1:48006 HTTP/1.1 CONNECT //example.com:443
PROXY   : 2026/12/18 15:30:53 handler.go:49: ERROR    Can't satisfy CONNECT request: bad response from upstream proxy server: 407 Auth Failed suspicious
PROXY   : 2026/12/18 15:32:54 handler.go:104: INFO     Request: 127.0.0.1:41320 HTTP/1.1 CONNECT //example.com:443
PROXY   : 2026/12/18 15:32:55 handler.go:49: ERROR    Can't satisfy CONNECT request: bad response from upstream proxy server: 407 Auth Failed suspicious
PROXY   : 2026/12/18 15:32:57 handler.go:104: INFO     Request: 127.0.0.1:41334 HTTP/1.1 CONNECT //gemini.google.com:443
PROXY   : 2026/12/18 15:33:02 handler.go:104: INFO     Request: 127.0.0.1:41344 HTTP/1.1 CONNECT //example.com:443
PROXY   : 2026/12/18 15:33:17 handler.go:49: ERROR    Can't satisfy CONNECT request: dial tcp 31.210.91.240:22225: operation was canceled
PROXY   : 2026/12/18 15:33:17 handler.go:104: INFO     Request: 127.0.0.1:42994 HTTP/1.1 CONNECT //example.com:443
PROXY   : 2026/12/18 15:33:22 handler.go:49: ERROR    Can't satisfy CONNECT request: dial tcp 31.210.91.240:22225: operation was canceled
`

func fired(w *holaWatch) bool {
	select {
	case <-w.bad:
		return true
	default:
		return false
	}
}

func TestHolaWatchFiresOnARefusedSession(t *testing.T) {
	var passed bytes.Buffer
	w := newHolaWatch(&passed)
	// Written in odd-sized pieces, the way a pipe delivers it.
	for _, part := range strings.SplitAfter(holaBadSessionLog, "e") {
		w.Write([]byte(part))
	}
	if !fired(w) {
		t.Fatal("a session that fails most connections must be reported")
	}
	want := ""
	for _, l := range strings.SplitAfter(holaBadSessionLog, "\n") {
		if !strings.Contains(l, "Request:") {
			want += l
		}
	}
	if passed.String() != want {
		t.Errorf("only the line per connection may be left out of the log, got:\n%s", passed.String())
	}
}

func TestHolaWatchLeavesAWorkingSessionAlone(t *testing.T) {
	w := newHolaWatch(io.Discard)
	for i := 0; i < 60; i++ { // plenty of traffic, nothing failing
		w.Write([]byte("PROXY   : 2026/12/18 14:36:37 handler.go:104: INFO     Request: 127.0.0.1:33396 HTTP/1.1 CONNECT //example.com:443\n"))
	}
	if fired(w) {
		t.Fatal("a session without failures must not be restarted")
	}
	// A few failures among many good connections (a site that is down) are normal.
	w2 := newHolaWatch(io.Discard)
	for i := 0; i < 20; i++ {
		w2.Write([]byte("INFO     Request: 127.0.0.1:1 HTTP/1.1 CONNECT //example.com:443\n"))
	}
	for i := 0; i < 4; i++ {
		w2.Write([]byte("ERROR    Can't satisfy CONNECT request: dial tcp 192.0.2.1:443: connection refused\n"))
	}
	if fired(w2) {
		t.Fatal("4 failures out of 20 connections is not a dead session")
	}
}

func TestHolaWatchForgetsOldFailures(t *testing.T) {
	w := newHolaWatch(io.Discard)
	old := time.Now().Add(-10 * time.Minute)
	w.mu.Lock()
	for i := 0; i < 2; i++ {
		w.note("INFO     Request: x CONNECT //a:443", old)
		w.note("ERROR    Can't satisfy CONNECT request: x", old)
	}
	// Two fresh failures: with the old ones still counted this would reach three.
	now := time.Now()
	w.note("INFO     Request: x CONNECT //a:443", now)
	w.note("ERROR    Can't satisfy CONNECT request: x", now)
	w.mu.Unlock()
	if fired(w) {
		t.Fatal("failures from ten minutes ago must not count")
	}
}

func TestHolaPauseBacksOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hola-restarts.json")
	now := time.Now()
	var got []time.Duration
	for i := 0; i < 8; i++ {
		got = append(got, holaPause(path, now.Add(time.Duration(i)*time.Minute)))
	}
	want := []time.Duration{5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 15 * time.Minute, 15 * time.Minute, 15 * time.Minute, 15 * time.Minute, 15 * time.Minute}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("pause %d = %v, want %v (all: %v)", i, got[i], want[i], got)
		}
	}
	// After half an hour without trouble it starts over.
	if d := holaPause(path, now.Add(2*time.Hour)); d != holaBasePause {
		t.Errorf("after a quiet period the pause should reset, got %v", d)
	}
	// A missing or unreadable file is just the first time.
	if d := holaPause(filepath.Join(t.TempDir(), "none.json"), now); d != holaBasePause {
		t.Errorf("first pause = %v", d)
	}
}

func TestHolaWatchBootstrapLoop(t *testing.T) {
	w := newHolaWatch(io.Discard)
	for i := 0; i < holaMaxBoot; i++ {
		w.note("CRED ERROR credservice.go:32: Configuration bootstrap error: temporary ban detected.", time.Now())
	}
	select {
	case <-w.bad:
		if !w.bootstrap {
			t.Fatal("bootstrap flag not set")
		}
	default:
		t.Fatal("watchdog did not fire on a bootstrap loop")
	}
}

func TestHolaWarpPause(t *testing.T) {
	for in, want := range map[time.Duration]time.Duration{5 * time.Minute: 20 * time.Second, 10 * time.Minute: 40 * time.Second, 15 * time.Minute: time.Minute} {
		if got := holaWarpPause(in); got != want {
			t.Errorf("holaWarpPause(%v) = %v, want %v", in, got, want)
		}
	}
}
