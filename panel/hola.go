package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The Hola engine: the free proxies of the Hola browser extension, in a country
// you pick, through hola-proxy (an open-source MIT client, built in CI from a
// pinned commit). It registers an anonymous user by itself; nothing to sign up
// for. The service is unofficial and may stop working.
//
// hola-proxy only offers an HTTP proxy, but every location must speak SOCKS5,
// so `run-location` runs it on a private loopback port and serves the
// location's SOCKS5 port itself, turning each SOCKS5 CONNECT into an HTTP
// CONNECT to it. Both run in the unit's cgroup, so stopping the unit stops both.

// Countries Hola offers (its client's own list); the code is lower-cased when
// passed on.
var holaRegions = []regionChoice{
	{"AR", "Argentina"}, {"AT", "Austria"}, {"AU", "Australia"}, {"BE", "Belgium"}, {"BG", "Bulgaria"},
	{"BR", "Brazil"}, {"CA", "Canada"}, {"CH", "Switzerland"}, {"CL", "Chile"}, {"CO", "Colombia"},
	{"CZ", "Czechia"}, {"DE", "Germany"}, {"DK", "Denmark"}, {"ES", "Spain"}, {"FI", "Finland"},
	{"FR", "France"}, {"GB", "United Kingdom"}, {"GR", "Greece"}, {"HK", "Hong Kong"}, {"HR", "Croatia"},
	{"HU", "Hungary"}, {"ID", "Indonesia"}, {"IE", "Ireland"}, {"IL", "Israel"}, {"IN", "India"},
	{"IS", "Iceland"}, {"IT", "Italy"}, {"JP", "Japan"}, {"KR", "South Korea"}, {"MX", "Mexico"},
	{"NL", "Netherlands"}, {"NO", "Norway"}, {"NZ", "New Zealand"}, {"PL", "Poland"}, {"RO", "Romania"},
	{"RU", "Russia"}, {"SE", "Sweden"}, {"SG", "Singapore"}, {"SK", "Slovakia"}, {"TR", "Turkey"},
	{"US", "United States"},
}

func holaArgs(t Tunnel, internalPort int) []string {
	return []string{"-country", strings.ToLower(t.Region),
		"-bind-address", fmt.Sprintf("%s:%d", loopbackListen, internalPort), "-proxy-type", "direct"}
}

// runHola runs hola-proxy and the SOCKS5 front for one location; it returns
// when hola-proxy exits (systemd then restarts the unit).
func runHola(t Tunnel) error {
	internal, err := freeLoopbackPort()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", loopbackListen, t.SocksPort))
	if err != nil {
		return err
	}
	defer ln.Close()
	cmd := exec.Command(holaBinary, holaArgs(t, internal)...)
	w := newHolaWatch(os.Stderr)
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		return err
	}
	log.Printf("hola: %s via hola-proxy on 127.0.0.1:%d, SOCKS5 on %s", strings.ToLower(t.Region), internal, ln.Addr())
	go serveSocksBridge(ln, fmt.Sprintf("%s:%d", loopbackListen, internal))
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return fmt.Errorf("hola-proxy exited: %v", err)
	case why := <-w.bad:
		pause := holaPause(filepath.Join(dataDir, t.Name, "hola-restarts.json"), time.Now())
		log.Printf("hola: Hola is refusing this session (%s). Asking for a new one in %v.", why, pause)
		cmd.Process.Kill()
		<-done
		ln.Close()
		time.Sleep(pause)
		return fmt.Errorf("the Hola session was refused (%s)", why)
	}
}

// ---- session watchdog ----

// hola-proxy never recovers from a session Hola has refused: when Hola's proxy
// answers "407 Auth Failed suspicious" (or stops answering), it keeps using the
// same anonymous user (for up to 48 hours) and every connection fails while the
// location sits at "connecting". So its own log is watched, and when most of
// the recent connections fail, hola-proxy is restarted to get a new session --
// after a pause that doubles each time this keeps happening, so Hola's
// registration is not hammered.

type holaEvent struct {
	at   time.Time
	fail bool
}

type holaWatch struct {
	out    io.Writer
	mu     sync.Mutex
	buf    []byte
	events []holaEvent
	fired  bool
	bad    chan string // gets one message when the session looks dead
}

const (
	holaWindow   = 5 * time.Minute
	holaMinFails = 3 // and at least half of the recent connections
)

func newHolaWatch(out io.Writer) *holaWatch { return &holaWatch{out: out, bad: make(chan string, 1)} }

// Write passes everything through to out and reads it line by line.
func (w *holaWatch) Write(p []byte) (int, error) {
	n, err := w.out.Write(p)
	w.mu.Lock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.note(string(w.buf[:i]), time.Now())
		w.buf = w.buf[i+1:]
	}
	if len(w.buf) > 8192 { // a runaway line without a newline
		w.buf = nil
	}
	w.mu.Unlock()
	return n, err
}

// note reads one log line (mu held). Every connection logs a "Request" line,
// and one that fails also logs "Can't satisfy CONNECT request".
func (w *holaWatch) note(line string, now time.Time) {
	switch {
	case strings.Contains(line, "Request:") && strings.Contains(line, "CONNECT"):
		w.events = append(w.events, holaEvent{now, false})
	case strings.Contains(line, "Can't satisfy CONNECT request"):
		w.events = append(w.events, holaEvent{now, true})
	default:
		return
	}
	cut := 0
	for cut < len(w.events) && now.Sub(w.events[cut].at) > holaWindow {
		cut++
	}
	w.events = w.events[cut:]
	requests, fails := 0, 0
	for _, e := range w.events {
		if e.fail {
			fails++
		} else {
			requests++
		}
	}
	if !w.fired && fails >= holaMinFails && fails*2 >= requests {
		w.fired = true
		w.bad <- fmt.Sprintf("%d of the last %d connections failed", fails, requests)
	}
}

// A variable so the CI test doesn't wait 45 seconds.
var holaBasePause = 45 * time.Second

type holaRestartMark struct {
	Count int   `json:"count"`
	Last  int64 `json:"last"`
}

// holaPause is how long to wait before asking Hola for a new session: 45
// seconds, doubling each time this happens again (up to 15 minutes), and
// starting over once things have been fine for half an hour. The count is kept
// in a small file because every attempt is a new process.
func holaPause(path string, now time.Time) time.Duration {
	var m holaRestartMark
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &m)
	}
	if m.Last == 0 || now.Sub(time.Unix(m.Last, 0)) > 30*time.Minute {
		m.Count = 0
	}
	d := holaBasePause << uint(min(m.Count, 5))
	if d > 15*time.Minute {
		d = 15 * time.Minute
	}
	m.Count++
	m.Last = now.Unix()
	if b, err := json.Marshal(m); err == nil {
		os.WriteFile(path, b, 0o600)
	}
	return d
}

// ---- SOCKS5 -> HTTP CONNECT bridge ----

func serveSocksBridge(ln net.Listener, httpProxy string) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go socksBridgeConn(c, httpProxy)
	}
}

func socksReply(c net.Conn, code byte) {
	c.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0})
}

// validBridgeHost keeps anything that could break the CONNECT line (spaces,
// control characters, slashes) out of it; a SOCKS5 client chooses this text.
func validBridgeHost(h string) bool {
	if h == "" || len(h) > 253 {
		return false
	}
	for _, r := range h {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_' || r == ':'
		if !ok {
			return false
		}
	}
	return true
}

func socksBridgeConn(c net.Conn, httpProxy string) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(20 * time.Second))
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(c, hdr); err != nil || hdr[0] != 5 {
		return
	}
	methods := make([]byte, hdr[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	if !bytes.Contains(methods, []byte{0}) {
		c.Write([]byte{5, 0xff})
		return
	}
	c.Write([]byte{5, 0})

	req := make([]byte, 4)
	if _, err := io.ReadFull(c, req); err != nil || req[0] != 5 {
		return
	}
	if req[1] != 1 { // only CONNECT
		socksReply(c, 7)
		return
	}
	var host string
	switch req[3] {
	case 1:
		ip := make([]byte, 4)
		if _, err := io.ReadFull(c, ip); err != nil {
			return
		}
		host = net.IP(ip).String()
	case 4:
		ip := make([]byte, 16)
		if _, err := io.ReadFull(c, ip); err != nil {
			return
		}
		host = net.IP(ip).String()
	case 3:
		l := make([]byte, 1)
		if _, err := io.ReadFull(c, l); err != nil {
			return
		}
		name := make([]byte, l[0])
		if _, err := io.ReadFull(c, name); err != nil {
			return
		}
		host = string(name)
	default:
		socksReply(c, 8)
		return
	}
	pb := make([]byte, 2)
	if _, err := io.ReadFull(c, pb); err != nil {
		return
	}
	if !validBridgeHost(host) {
		socksReply(c, 8)
		return
	}
	target := net.JoinHostPort(host, strconv.Itoa(int(pb[0])<<8|int(pb[1])))

	up, err := net.DialTimeout("tcp", httpProxy, 10*time.Second)
	if err != nil {
		socksReply(c, 1)
		return
	}
	defer up.Close()
	up.SetDeadline(time.Now().Add(20 * time.Second))
	fmt.Fprintf(up, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
	br := bufio.NewReader(up)
	status, err := br.ReadString('\n')
	if err != nil {
		socksReply(c, 1)
		return
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			socksReply(c, 1)
			return
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	if f := strings.Fields(status); len(f) < 2 || f[1] != "200" {
		socksReply(c, 5)
		return
	}
	socksReply(c, 0)
	c.SetDeadline(time.Time{})
	up.SetDeadline(time.Time{})
	go func() {
		io.Copy(up, c)
		if tc, ok := up.(*net.TCPConn); ok {
			tc.CloseWrite()
		}
	}()
	io.Copy(c, br) // br may already hold bytes the proxy sent after its answer
}
