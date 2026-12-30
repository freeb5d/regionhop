package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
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
	{"AE", "United Arab Emirates"}, {"AR", "Argentina"}, {"AT", "Austria"}, {"AU", "Australia"}, {"BD", "Bangladesh"}, {"BE", "Belgium"}, {"BG", "Bulgaria"},
	{"BR", "Brazil"}, {"CA", "Canada"}, {"CH", "Switzerland"}, {"CL", "Chile"}, {"CO", "Colombia"},
	{"CZ", "Czechia"}, {"DE", "Germany"}, {"DK", "Denmark"}, {"EG", "Egypt"}, {"ES", "Spain"}, {"FI", "Finland"},
	{"FR", "France"}, {"GB", "United Kingdom"}, {"GR", "Greece"}, {"HK", "Hong Kong"}, {"HR", "Croatia"},
	{"HU", "Hungary"}, {"ID", "Indonesia"}, {"IE", "Ireland"}, {"IL", "Israel"}, {"IN", "India"},
	{"IS", "Iceland"}, {"IT", "Italy"}, {"JP", "Japan"}, {"KR", "South Korea"}, {"MX", "Mexico"},
	{"NL", "Netherlands"}, {"NO", "Norway"}, {"NZ", "New Zealand"}, {"PE", "Peru"}, {"PH", "Philippines"}, {"PL", "Poland"}, {"RO", "Romania"},
	{"PT", "Portugal"}, {"RU", "Russia"}, {"SA", "Saudi Arabia"}, {"SE", "Sweden"}, {"SG", "Singapore"}, {"SK", "Slovakia"}, {"TR", "Turkey"},
	{"US", "United States"}, {"VE", "Venezuela"},
}

// Shown in the panel and the bot in alphabetical order of the name.
func init() {
	sort.Slice(holaRegions, func(i, j int) bool { return holaRegions[i].Label < holaRegions[j].Label })
}

// holaArgs is hola-proxy's command line. With viaPort set, every connection it
// makes (including its registration) goes out through that local SOCKS5 proxy
// (a WARP exit), so Hola sees that address instead of this server's.
func holaArgs(t Tunnel, internalPort, viaPort int) []string {
	args := []string{"-country", strings.ToLower(t.Region),
		"-bind-address", fmt.Sprintf("%s:%d", loopbackListen, internalPort), "-proxy-type", "direct"}
	if viaPort != 0 {
		args = append(args, "-proxy", fmt.Sprintf("socks5h://%s:%d", loopbackListen, viaPort))
	}
	return args
}

// runHola runs hola-proxy and the SOCKS5 front for one location; it returns
// when something it runs exits (systemd then restarts the unit). For
// "Hola + WARP" it first starts a WARP exit of its own and puts Hola behind it.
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

	var warpDone chan error // nil (never ready) when there is no WARP in front
	viaPort := 0
	if t.engine() == engineHolaWarp {
		if viaPort, err = freeLoopbackPort(); err != nil {
			return err
		}
		dir := filepath.Join(dataDir, t.Name)
		var warp *exec.Cmd
		if warp, warpDone, err = startWarp(dir, viaPort); err != nil {
			return err
		}
		defer func() { warp.Process.Kill() }()
		if err := waitPortListening(fmt.Sprintf("%s:%d", loopbackListen, viaPort), warpDone, 2*time.Minute); err != nil {
			return fmt.Errorf("the WARP exit in front of Hola did not start: %w", err)
		}
		log.Printf("hola: WARP exit ready on 127.0.0.1:%d", viaPort)
	}

	args := holaArgs(t, internal, viaPort)
	upstream := ""
	if up := upstreamArgs(); viaPort == 0 && up != nil {
		upstream = up[1]
		args = append(args, up...)
		// hola-proxy started without a working upstream looks like a session Hola
		// refused, which is answered with minutes of waiting. Psiphon and
		// opera-proxy keep retrying by themselves.
		waitUpstream(upstream)
	}
	cmd := exec.Command(holaBinary, args...)
	w := newHolaWatch(os.Stderr)
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() { cmd.Process.Kill() }()
	log.Printf("hola: %s via hola-proxy on 127.0.0.1:%d, SOCKS5 on %s", strings.ToLower(t.Region), internal, ln.Addr())
	go serveSocksBridge(ln, fmt.Sprintf("%s:%d", loopbackListen, internal))
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return fmt.Errorf("hola-proxy exited: %v", err)
	case err := <-warpDone:
		return fmt.Errorf("the WARP exit in front of Hola exited: %v", err)
	case why := <-w.bad:
		if upstream != "" && !upstreamAnswers(upstream) {
			return fmt.Errorf("the upstream stopped answering") // not Hola's doing: no pause
		}
		pause := holaPause(filepath.Join(dataDir, t.Name, "hola-restarts.json"), time.Now())
		if t.engine() == engineHolaWarp {
			// Hola refused this WARP address (many people share them), not our
			// server: a new WARP account and endpoint is another address, so
			// there is little to wait for.
			forgetWarpAccount(t.Name)
			pause = holaWarpPause(pause)
		}
		log.Printf("hola: Hola is refusing this session (%s). Asking for a new one in %v.", why, pause)
		cmd.Process.Kill()
		<-done
		ln.Close()
		time.Sleep(pause)
		return fmt.Errorf("the Hola session was refused (%s)", why)
	}
}

// waitPortListening waits until something accepts connections on addr, giving up
// if `exited` reports the program died or the time runs out.
func waitPortListening(addr string, exited <-chan error, max time.Duration) error {
	deadline := time.Now().Add(max)
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			return fmt.Errorf("it exited: %v", err)
		default:
		}
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			c.Close()
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("nothing listening on %s after %v", addr, max)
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
	out       io.Writer
	mu        sync.Mutex
	buf       []byte
	events    []holaEvent // of the last holaWindow; requests and fails count them
	requests  int
	fails     int
	fired     bool
	bad       chan string // gets one message when the session looks dead
	boot      int         // "Configuration bootstrap error" lines since the last connection
	bootstrap bool        // the session never got started (as opposed to being refused later)
}

const (
	holaWindow   = 5 * time.Minute
	holaMinFails = 3 // and at least half of the recent connections
	// hola-proxy retries "Configuration bootstrap error" once a second for ever
	// when Hola refuses to register this IP (e.g. a WARP address it has banned).
	holaMaxBoot = 20
)

func newHolaWatch(out io.Writer) *holaWatch { return &holaWatch{out: out, bad: make(chan string, 1)} }

// Write reads the log line by line and passes it on to out, except the line
// hola-proxy prints for every single connection: under real traffic that is
// most of the journal, and it lists the visited sites.
func (w *holaWatch) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		line := string(w.buf[:i+1])
		w.note(line, time.Now())
		if !isHolaRequest(line) {
			io.WriteString(w.out, line)
		}
		w.buf = w.buf[i+1:]
	}
	if len(w.buf) > 8192 { // a runaway line without a newline
		w.out.Write(w.buf)
		w.buf = nil
	}
	return len(p), nil
}

func isHolaRequest(line string) bool {
	return strings.Contains(line, "Request:") && strings.Contains(line, "CONNECT")
}

// note reads one log line (mu held). Every connection logs a "Request" line,
// and one that fails also logs "Can't satisfy CONNECT request".
func (w *holaWatch) note(line string, now time.Time) {
	switch {
	case strings.Contains(line, "Configuration bootstrap error"):
		w.boot++
		if !w.fired && w.boot >= holaMaxBoot {
			w.fired, w.bootstrap = true, true
			w.bad <- fmt.Sprintf("Hola would not register a session (%d bootstrap errors in a row)", w.boot)
		}
		return
	case isHolaRequest(line):
		w.boot = 0
		w.requests++
		w.events = append(w.events, holaEvent{now, false})
	case strings.Contains(line, "Can't satisfy CONNECT request"):
		w.fails++
		w.events = append(w.events, holaEvent{now, true})
	default:
		return
	}
	cut := 0
	for cut < len(w.events) && now.Sub(w.events[cut].at) > holaWindow {
		if w.events[cut].fail {
			w.fails--
		} else {
			w.requests--
		}
		cut++
	}
	w.events = w.events[cut:]
	if !w.fired && w.fails >= holaMinFails && w.fails*2 >= w.requests {
		w.fired = true
		w.bad <- fmt.Sprintf("%d of the last %d connections failed", w.fails, w.requests)
	}
}

// holaWarpPause shortens the wait for Hola + WARP: the 5/10/15 minutes of a
// direct Hola become 20/40/60 seconds, because the next try comes from another
// address.
func holaWarpPause(direct time.Duration) time.Duration { return direct / 15 }

// A variable so the CI test doesn't wait minutes. Hola's limit is per IP, so
// asking again soon does not help and can make it worse.
var holaBasePause = 5 * time.Minute

type holaRestartMark struct {
	Count int   `json:"count"`
	Last  int64 `json:"last"`
}

// holaPause is how long to wait before asking Hola for a new session: 5
// minutes, doubling each time this happens again (up to 15 minutes), and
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
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil { // e.g. out of file descriptors for a moment: keep serving
			time.Sleep(100 * time.Millisecond)
			continue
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
