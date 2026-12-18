package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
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
	got := strings.Join(holaArgs(Tunnel{Name: "h1", Engine: "hola", Region: "GB", SocksPort: 19070}, 45678), " ")
	if got != "-country gb -bind-address 127.0.0.1:45678 -proxy-type direct" {
		t.Errorf("args: %s", got)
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
