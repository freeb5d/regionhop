package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	mrand "math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/curve25519"
)

// The WARP engine: a free, anonymous Cloudflare WARP account, run as an Xray
// WireGuard outbound behind a SOCKS5 inbound on the location's port (the same
// Xray the V2Ray upstream uses). There is nothing to sign up for: the
// account is created by the same client API Cloudflare's own apps use.
//
// That API is not documented and may change, and WARP cannot be pointed at a
// country: the exit is whatever Cloudflare serves near this server. A new
// account usually gets a new exit IP, which is how "new IP" works for it.

var warpAPI = "https://api.cloudflareclient.com/v0a2158"

const (
	warpClientVersion = "a-6.11-2223"
	warpUserAgent     = "okhttp/3.12.1"
	warpEndpointPort  = "2408"
	// How long to wait after a failed registration before the unit exits (and
	// systemd restarts it), so a rate limit is not hammered.
	warpRetryPause = 60 * time.Second
)

type warpAccount struct {
	ID         string `json:"id"`
	Token      string `json:"token"`
	PrivateKey string `json:"private_key"` // base64
	PeerKey    string `json:"peer_key"`    // base64
	Endpoint   string `json:"endpoint"`    // host:port
	V4         string `json:"v4"`
	V6         string `json:"v6"`
	ClientID   string `json:"client_id"` // base64, three bytes: the WireGuard "reserved" field
}

func warpAccountPath(name string) string {
	return filepath.Join(dataDir, name, "warp.json")
}

func loadWarpAccount(path string) (*warpAccount, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var a warpAccount
	if err := json.Unmarshal(b, &a); err != nil {
		return nil, err
	}
	if a.PrivateKey == "" || a.PeerKey == "" || a.V4 == "" {
		return nil, fmt.Errorf("incomplete WARP account file")
	}
	return &a, nil
}

func saveWarpAccount(path string, a *warpAccount) error {
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// forgetWarpAccount deletes a location's account so its next start registers
// a new one (a restart with the same account usually keeps the same exit IP).
func forgetWarpAccount(name string) { os.Remove(warpAccountPath(name)) }

type warpRegConfig struct {
	ClientID string `json:"client_id"`
	Peers    []struct {
		PublicKey string `json:"public_key"`
		Endpoint  struct {
			Host string `json:"host"`
			V4   string `json:"v4"`
		} `json:"endpoint"`
	} `json:"peers"`
	Interface struct {
		Addresses struct {
			V4 string `json:"v4"`
			V6 string `json:"v6"`
		} `json:"addresses"`
	} `json:"interface"`
}

type warpRegResponse struct {
	ID     string        `json:"id"`
	Token  string        `json:"token"`
	Config warpRegConfig `json:"config"`
	Result *struct {
		ID     string        `json:"id"`
		Token  string        `json:"token"`
		Config warpRegConfig `json:"config"`
	} `json:"result"`
}

// warpRegister creates a new anonymous account.
func warpRegister(ctx context.Context) (*warpAccount, error) {
	var priv [32]byte
	if _, err := rand.Read(priv[:]); err != nil {
		return nil, err
	}
	priv[0] &= 248
	priv[31] = (priv[31] & 127) | 64
	pub, err := curve25519.X25519(priv[:], curve25519.Basepoint)
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]any{
		"key":          base64.StdEncoding.EncodeToString(pub),
		"install_id":   "",
		"fcm_token":    "",
		"tos":          time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		"model":        "PC",
		"type":         "Android",
		"locale":       "en_US",
		"warp_enabled": true,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, warpAPI+"/reg", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", warpUserAgent)
	req.Header.Set("CF-Client-Version", warpClientVersion)
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("WARP registration: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, fmt.Errorf("WARP registration: HTTP %d %s", resp.StatusCode, msg)
	}
	var r warpRegResponse
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("WARP registration: unreadable answer")
	}
	id, token, cfg := r.ID, r.Token, r.Config
	if r.Result != nil { // some API versions wrap the answer in "result"
		id, token, cfg = r.Result.ID, r.Result.Token, r.Result.Config
	}
	if id == "" || len(cfg.Peers) == 0 || cfg.Interface.Addresses.V4 == "" {
		return nil, fmt.Errorf("WARP registration: the answer has no peer or address")
	}
	a := &warpAccount{
		ID: id, Token: token,
		PrivateKey: base64.StdEncoding.EncodeToString(priv[:]),
		PeerKey:    cfg.Peers[0].PublicKey,
		V4:         cfg.Interface.Addresses.V4, V6: cfg.Interface.Addresses.V6,
		ClientID: cfg.ClientID,
	}
	// Prefer the endpoint's address (no DNS needed to start); the port the API
	// reports is 0, WARP's WireGuard port is 2408.
	host := cfg.Peers[0].Endpoint.V4
	if h, _, ok := strings.Cut(host, ":"); ok {
		host = h
	}
	if host == "" {
		host = "engage.cloudflareclient.com"
	}
	a.Endpoint = host + ":" + warpEndpointPort
	return a, nil
}

func withPrefix(addr string, bits int) string {
	if addr == "" || strings.Contains(addr, "/") {
		return addr
	}
	return fmt.Sprintf("%s/%d", addr, bits)
}

// Cloudflare's WARP endpoint ranges. Different addresses in them are different
// machines, which is what gives a restarted location another exit address.
// 162.159.192.x and .193.x are left out: many addresses there do not answer.
var warpEndpointNets = []string{"162.159.195.", "188.114.96.", "188.114.97.", "188.114.98.", "188.114.99."}

// The UDP ports WARP answers on. Some networks block 2408 and let others through.
var warpEndpointPorts = []string{warpEndpointPort, "500", "1701", "4500"}

func randomWarpEndpoint(port string) string {
	return fmt.Sprintf("%s%d:%s", warpEndpointNets[mrand.IntN(len(warpEndpointNets))], 1+mrand.IntN(254), port)
}

// warpProbeEndpoints is switched off by tests that run a stand-in for Xray.
var warpProbeEndpoints = true

// warpEndpointWait is how long one endpoint gets to answer; a working one
// needs a second or two.
const warpEndpointWait = 4 * time.Second

// startWarpXray runs Xray with the account on the first endpoint, one per WARP
// port, that carries traffic. The process that passed the check is the one that
// stays: a second connection with the same account does not always come up. It
// returns nil if no endpoint answers; the caller is offline meanwhile, about
// 16 s at most. done receives Xray's exit.
func startWarpXray(dir string, acct *warpAccount, port int) (cmd *exec.Cmd, done chan error, err error) {
	addr := fmt.Sprintf("%s:%d", loopbackListen, port)
	for _, p := range warpEndpointPorts {
		acct.Endpoint = randomWarpEndpoint(p)
		if err := writeWarpConfig(dir, acct, port); err != nil {
			return nil, nil, err
		}
		cmd := exec.Command(warpBinary, "run", "-c", filepath.Join(dir, "xray.json"))
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if err := cmd.Start(); err != nil {
			return nil, nil, err
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		if !warpProbeEndpoints || warpAnswers(addr) {
			log.Printf("WARP: using endpoint %s", acct.Endpoint)
			return cmd, done, nil
		}
		cmd.Process.Kill()
		<-done // so the port is free for the next one
		log.Printf("WARP: endpoint %s does not answer", acct.Endpoint)
	}
	return nil, nil, nil
}

// warpAnswers waits for a real request through the proxy to be answered:
// Xray's SOCKS port accepts a connection before the tunnel behind it works.
func warpAnswers(addr string) bool {
	for deadline := time.Now().Add(warpEndpointWait); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if probeHTTPWithin(addr, time.Until(deadline)).OK {
			return true
		}
	}
	return false
}

// warpXrayConfig is the Xray config that exposes the account as a SOCKS5
// proxy on 127.0.0.1:port.
func warpXrayConfig(a *warpAccount, port int) map[string]any {
	addrs := []string{withPrefix(a.V4, 32)}
	if a.V6 != "" {
		addrs = append(addrs, withPrefix(a.V6, 128))
	}
	wg := map[string]any{
		"secretKey": a.PrivateKey,
		"address":   addrs,
		"mtu":       1280,
		"peers": []any{map[string]any{
			"publicKey":  a.PeerKey,
			"endpoint":   a.Endpoint,
			"allowedIPs": []string{"0.0.0.0/0", "::/0"},
		}},
	}
	// Cloudflare identifies the device by the first bytes of its client id.
	if raw, err := base64.StdEncoding.DecodeString(a.ClientID); err == nil && len(raw) == 3 {
		wg["reserved"] = []int{int(raw[0]), int(raw[1]), int(raw[2])}
	}
	return map[string]any{
		"log": map[string]any{"loglevel": "warning", "access": "none"},
		"dns": map[string]any{"servers": []string{"1.1.1.1", "1.0.0.1"}},
		"inbounds": []any{map[string]any{
			"tag": "warp-in", "listen": loopbackListen, "port": port,
			"protocol": "socks", "settings": map[string]any{"auth": "noauth", "udp": false},
		}},
		"outbounds": []any{map[string]any{"tag": "warp", "protocol": "wireguard", "settings": wg}},
	}
}

// startWarp starts the location's WARP exit as a SOCKS5 proxy on port,
// registering an account first if there is none. An account that no endpoint
// answers for is replaced instead of kept: some never connect. On failure it
// waits before returning, so systemd's restart does not hammer Cloudflare's
// registration API.
func startWarp(dir string, port int) (*exec.Cmd, chan error, error) {
	path := filepath.Join(dir, "warp.json")
	for i := 0; i < warpAccountTries; i++ {
		acct, err := warpAccountFor(path)
		if err != nil {
			return nil, nil, err
		}
		cmd, done, err := warpStartXray(dir, acct, port)
		if err != nil || cmd != nil {
			return cmd, done, err
		}
		log.Printf("WARP: no server answers for this account; trying a new one")
		os.Remove(path)
	}
	log.Printf("WARP: %d accounts in a row got no answer; this server's network may block WARP (waiting %v before trying again)", warpAccountTries, warpDeadPause)
	time.Sleep(warpDeadPause)
	return nil, nil, fmt.Errorf("no WARP server answered")
}

// runWarp is a WARP location's unit: it lives as long as Xray does.
func runWarp(t Tunnel) error {
	_, done, err := startWarp(filepath.Join(dataDir, t.Name), t.SocksPort)
	if err != nil {
		return err
	}
	return fmt.Errorf("xray exited: %v", <-done)
}

const warpAccountTries = 3

// So a server that cannot reach WARP does not keep registering accounts. A
// variable so tests can replace it.
var warpDeadPause = 2 * time.Minute

var warpStartXray = startWarpXray // replaced by tests

// warpAccountFor returns the saved account, or registers and saves a new one.
func warpAccountFor(path string) (*warpAccount, error) {
	if acct, err := loadWarpAccount(path); err == nil {
		return acct, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	acct, err := warpRegister(ctx)
	if err != nil {
		log.Printf("%v (waiting %v before trying again)", err, warpRetryPause)
		time.Sleep(warpRetryPause)
		return nil, err
	}
	if err := saveWarpAccount(path, acct); err != nil {
		return nil, err
	}
	log.Printf("WARP: registered a new account")
	return acct, nil
}

func writeWarpConfig(dir string, acct *warpAccount, port int) error {
	body, err := json.MarshalIndent(warpXrayConfig(acct, port), "", "  ")
	if err != nil {
		return err
	}
	cfg := filepath.Join(dir, "xray.json")
	if err := os.WriteFile(cfg+".tmp", body, 0o600); err != nil {
		return err
	}
	return os.Rename(cfg+".tmp", cfg)
}
