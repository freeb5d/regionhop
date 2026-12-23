package main

import (
	"net"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeWarpAPI answers like Cloudflare's client API; wrapped puts the answer
// under "result" as some API versions do.
func fakeWarpAPI(t *testing.T, wrapped bool, hits *atomic.Int32) {
	cfg := map[string]any{
		"client_id": base64.StdEncoding.EncodeToString([]byte{7, 8, 9}),
		"peers": []any{map[string]any{
			"public_key": "bmFOd0NVZlFwUjVXQzVkZ3ZnUjJIc2xZTHV3MWN6U1U=",
			"endpoint":   map[string]any{"host": "engage.cloudflareclient.com:2408", "v4": "162.159.192.1:0"},
		}},
		"interface": map[string]any{"addresses": map[string]any{"v4": "172.16.0.2", "v6": "2606:4700:110:8a36::2"}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method != "POST" || r.URL.Path != "/reg" || r.Header.Get("CF-Client-Version") == "" {
			w.WriteHeader(404)
			return
		}
		var req map[string]any
		json.NewDecoder(r.Body).Decode(&req)
		if k, _ := req["key"].(string); len(k) != 44 { // a base64 curve25519 public key
			w.WriteHeader(400)
			return
		}
		ans := map[string]any{"id": "dev-1", "token": "tok", "config": cfg}
		if wrapped {
			ans = map[string]any{"result": ans}
		}
		json.NewEncoder(w).Encode(ans)
	}))
	old := warpAPI
	warpAPI = srv.URL
	t.Cleanup(func() { warpAPI = old; srv.Close() })
}

func TestWarpRegister(t *testing.T) {
	for _, wrapped := range []bool{false, true} {
		var hits atomic.Int32
		fakeWarpAPI(t, wrapped, &hits)
		a, err := warpRegister(context.Background())
		if err != nil {
			t.Fatalf("wrapped=%v: %v", wrapped, err)
		}
		if a.ID != "dev-1" || a.V4 != "172.16.0.2" || a.Endpoint != "162.159.192.1:2408" || a.ClientID == "" {
			t.Errorf("wrapped=%v: %+v", wrapped, a)
		}
		if raw, _ := base64.StdEncoding.DecodeString(a.PrivateKey); len(raw) != 32 {
			t.Errorf("private key is not 32 bytes: %q", a.PrivateKey)
		}
	}
}

func TestWarpRegisterRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		w.Write([]byte("rate limited"))
	}))
	defer srv.Close()
	old := warpAPI
	warpAPI = srv.URL
	defer func() { warpAPI = old }()
	if _, err := warpRegister(context.Background()); err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("want a 429 error, got %v", err)
	}
}

func TestWarpXrayConfig(t *testing.T) {
	a := &warpAccount{PrivateKey: "priv", PeerKey: "peer", Endpoint: "162.159.192.1:2408",
		V4: "172.16.0.2", V6: "2606:4700::2", ClientID: base64.StdEncoding.EncodeToString([]byte{7, 8, 9})}
	b, _ := json.Marshal(warpXrayConfig(a, 19050))
	s := string(b)
	for _, want := range []string{
		`"listen":"127.0.0.1"`, `"port":19050`, `"protocol":"socks"`, `"protocol":"wireguard"`,
		`"secretKey":"priv"`, `"publicKey":"peer"`, `"endpoint":"162.159.192.1:2408"`,
		`"172.16.0.2/32"`, `"2606:4700::2/128"`, `"reserved":[7,8,9]`, `"mtu":1280`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("config lacks %s\n%s", want, s)
		}
	}
	// No client id: no reserved field.
	a.ClientID = ""
	if b, _ := json.Marshal(warpXrayConfig(a, 19050)); strings.Contains(string(b), "reserved") {
		t.Error("reserved must be left out without a client id")
	}
}

// The account is created once and reused; forgetting it makes the next start
// register a new one (that is what "new IP" does for WARP).
func TestPrepareWarpReusesTheAccount(t *testing.T) {
	var hits atomic.Int32
	fakeWarpAPI(t, false, &hits)
	dir := t.TempDir()
	tun := Tunnel{Name: "w1", Engine: "warp", SocksPort: 19051}

	if err := prepareWarpIn(dir, tun); err != nil {
		t.Fatal(err)
	}
	first, err := loadWarpAccount(filepath.Join(dir, "warp.json"))
	if err != nil || hits.Load() != 1 {
		t.Fatalf("first start: %v hits=%d", err, hits.Load())
	}
	if fi, _ := os.Stat(filepath.Join(dir, "warp.json")); fi.Mode().Perm() != 0o600 && os.PathSeparator == '/' {
		t.Errorf("account file mode %v", fi.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(dir, "xray.json")); err != nil {
		t.Fatal("xray config not written")
	}

	if err := prepareWarpIn(dir, tun); err != nil || hits.Load() != 1 {
		t.Fatalf("second start must reuse the account: %v hits=%d", err, hits.Load())
	}
	again, _ := loadWarpAccount(filepath.Join(dir, "warp.json"))
	if again.PrivateKey != first.PrivateKey {
		t.Error("the account changed on a plain restart")
	}

	os.Remove(filepath.Join(dir, "warp.json")) // what forgetWarpAccount does
	if err := prepareWarpIn(dir, tun); err != nil || hits.Load() != 2 {
		t.Fatalf("after forgetting: %v hits=%d", err, hits.Load())
	}
	renewed, _ := loadWarpAccount(filepath.Join(dir, "warp.json"))
	if renewed.PrivateKey == first.PrivateKey {
		t.Error("a new account must have new keys")
	}
}

// The generated config must be one real Xray accepts (CI sets XRAY_BIN).
func TestWarpConfigAcceptedByXray(t *testing.T) {
	bin := os.Getenv("XRAY_BIN")
	if bin == "" {
		t.Skip("XRAY_BIN not set")
	}
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	a := &warpAccount{PrivateKey: key, PeerKey: key, Endpoint: "162.159.192.1:2408",
		V4: "172.16.0.2", V6: "2606:4700:110:8a36::2", ClientID: base64.StdEncoding.EncodeToString([]byte{1, 2, 3})}
	body, _ := json.Marshal(warpXrayConfig(a, 19059))
	path := filepath.Join(t.TempDir(), "warp-test.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := xrayTestWith(bin, path); err != nil {
		t.Fatalf("xray rejected the WARP config: %v\n%s", err, out)
	}
}

// A dead endpoint must be given up quickly: the location is offline meanwhile.
func TestDeadWarpEndpointIsGivenUpQuickly(t *testing.T) {
	bin := os.Getenv("XRAY_BIN")
	if bin == "" {
		t.Skip("XRAY_BIN not set")
	}
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	a := &warpAccount{PrivateKey: key, PeerKey: key, V4: "172.16.0.2"}
	start := time.Now()
	if warpEndpointWorks(bin, a, "192.0.2.1:2408") {
		t.Fatal("a dead endpoint passed the check")
	}
	if d := time.Since(start); d > warpEndpointWait+2*time.Second {
		t.Fatalf("took %v", d)
	}
}

func TestRandomWarpEndpoint(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		e := pickWarpEndpoint(false)
		host, port, err := net.SplitHostPort(e)
		if err != nil || port != "2408" || net.ParseIP(host) == nil {
			t.Fatalf("bad endpoint %q", e)
		}
		ok := false
		for _, p := range warpEndpointNets {
			ok = ok || strings.HasPrefix(host, p)
		}
		if !ok {
			t.Fatalf("%q is outside the WARP ranges", e)
		}
		seen[e] = true
	}
	if len(seen) < 20 {
		t.Errorf("only %d different endpoints in 200 tries", len(seen))
	}
}

func TestPickWarpEndpointIPv6(t *testing.T) {
	var v6 int
	for i := 0; i < 400; i++ {
		if e := pickWarpEndpoint(false); strings.HasPrefix(e, "[") {
			t.Fatalf("IPv6 endpoint %q without IPv6", e)
		}
		e := pickWarpEndpoint(true)
		if strings.HasPrefix(e, "[") {
			v6++
			host, port, err := net.SplitHostPort(e)
			if err != nil || port != "2408" || net.ParseIP(host) == nil || !strings.HasPrefix(host, "2606:4700:d") {
				t.Fatalf("bad IPv6 endpoint %q", e)
			}
		}
	}
	if v6 < 100 || v6 > 300 {
		t.Errorf("%d of 400 picks were IPv6, want about half", v6)
	}
}
