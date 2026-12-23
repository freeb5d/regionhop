package main

import (
	"sync/atomic"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Runs only with REGIONHOP_REAL_SYSTEMD=1 (CI, as root, on a machine with
// systemd): starts a transient psi-tunnel@citest unit that logs a
// Psiphon-style connect notice followed by 300 noise lines -- enough to push
// it out of the 200-line window -- and checks the real systemctl/journalctl
// paths still report it as active in the right region.
func TestRealSystemd(t *testing.T) {
	if os.Getenv("REGIONHOP_REAL_SYSTEMD") != "1" {
		t.Skip("REGIONHOP_REAL_SYSTEMD not set")
	}
	unit := "psi-tunnel@citest.service"
	script := `echo '{"data":{"count":1},"noticeType":"Tunnels","timestamp":"2026-01-01T00:00:00.000Z"}'
echo '{"data":{"serverRegion":"US"},"noticeType":"ConnectedServerRegion","timestamp":"2026-01-01T00:00:00.001Z"}'
i=0; while [ $i -lt 300 ]; do echo '{"data":{"message":"noise"},"noticeType":"Info","timestamp":"2026-01-01T00:00:01.000Z"}'; i=$((i+1)); done
sleep 120`
	if out, err := exec.Command("systemd-run", "--unit="+unit, "sh", "-c", script).CombinedOutput(); err != nil {
		t.Fatalf("systemd-run: %v\n%s", err, out)
	}
	defer exec.Command("systemctl", "stop", unit).Run()
	time.Sleep(3 * time.Second)

	states := loadUnitStates([]string{"citest", "nonexistent"})
	st := states["citest"]
	if st.Active != "active" || st.InvocationID == "" {
		t.Fatalf("citest state = %+v (all: %+v)", st, states)
	}
	if ne, ok := states["nonexistent"]; !ok || ne.Active != "inactive" {
		t.Fatalf("nonexistent state = %+v ok=%v (all: %+v)", ne, ok, states)
	}

	out, _ := tunnelLogs("citest", 200)
	if _, _, found := scanNotices(out); found {
		t.Fatal("expected the connect notice to be outside the 200-line window")
	}
	state, region := tunnelRunInfo("citest", st.InvocationID)
	if state != "active" || region != "US" {
		t.Fatalf("tunnelRunInfo = (%q, %q), want (active, US)", state, region)
	}
	// The next read only looks at new lines: a second later nothing new, then a
	// disconnect notice.
	expire := func() {
		runCacheMu.Lock()
		e := runCache["citest"]
		e.fetchedAt = e.fetchedAt.Add(-runInfoTTLActive)
		runCache["citest"] = e
		runCacheMu.Unlock()
	}
	if out, err := journalSince(st.InvocationID, time.Now().Add(-time.Minute)); err != nil || !strings.Contains(out, "ConnectedServerRegion") {
		t.Fatalf("journalSince: %v, %d bytes", err, len(out))
	}
	if out, err := journalSince(st.InvocationID, time.Now().Add(time.Hour)); err != nil || strings.Contains(out, "noticeType") {
		t.Fatalf("journalSince must skip older lines: %v %q", err, out)
	}
	expire()
	info := tunnelStatusInfo("citest", st)
	if info.State != "active" || info.Region != "US" {
		t.Fatalf("tunnelStatusInfo = %+v", info)
	}
}

// Auto restart against real units (REGIONHOP_REAL_SYSTEMD=1, CI as root):
// two running locations must be restarted (new invocation ID), a location in
// the registry that is stopped must stay stopped, and a running unit that is
// NOT in the registry (removed mid-wave) must be left alone. Goes through
// the real `sudo -n systemctl restart` path the panel uses.
func TestRealSystemdAutoRestart(t *testing.T) {
	if os.Getenv("REGIONHOP_REAL_SYSTEMD") != "1" {
		t.Skip("REGIONHOP_REAL_SYSTEMD not set")
	}
	if err := os.MkdirAll("/opt/psi-panel/data", 0o755); err != nil {
		t.Fatal(err)
	}
	reg := `[{"name":"arrun1","region":"","socks_port":19101},{"name":"arrun2","region":"","socks_port":19102},{"name":"arstopped","region":"","socks_port":19103}]`
	if err := os.WriteFile(registryPath, []byte(reg), 0o644); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(registryPath)

	running := []string{"arrun1", "arrun2", "arremoved"}
	for _, n := range running {
		unit := unitName(n)
		if out, err := exec.Command("systemd-run", "--unit="+unit, "sleep", "300").CombinedOutput(); err != nil {
			t.Fatalf("systemd-run %s: %v\n%s", unit, err, out)
		}
		defer exec.Command("systemctl", "stop", unit).Run()
	}
	time.Sleep(2 * time.Second)

	before := loadUnitStates(append(running, "arstopped"))
	for _, n := range running {
		if before[n].Active != "active" || before[n].InvocationID == "" {
			t.Fatalf("%s should be running before the wave: %+v", n, before[n])
		}
	}
	if before["arstopped"].Active == "active" {
		t.Fatalf("arstopped must not be running: %+v", before["arstopped"])
	}

	read := func() map[string]unitState {
		time.Sleep(2 * time.Second)
		unitStatesAt = time.Time{} // drop the 3s cache so the new state is read
		return loadUnitStates(append(running, "arstopped"))
	}

	// Wave 1: a schedule limited to arrun1 (plus the stopped arstopped, which
	// must stay stopped). arrun2 is running but NOT selected.
	(&app{}).restartAllRunning(autoRestartSettings{Only: []string{"arrun1", "arstopped"}})
	after1 := read()
	if after1["arrun1"].Active != "active" || after1["arrun1"].InvocationID == before["arrun1"].InvocationID {
		t.Errorf("selected arrun1 was not restarted: before %+v after %+v", before["arrun1"], after1["arrun1"])
	}
	if after1["arrun2"].InvocationID != before["arrun2"].InvocationID {
		t.Errorf("arrun2 was restarted although it was not selected")
	}

	// Wave 2: no selection = every location in the registry.
	(&app{}).restartAllRunning(autoRestartSettings{})
	after2 := read()
	for _, n := range []string{"arrun1", "arrun2"} {
		if after2[n].Active != "active" {
			t.Errorf("%s should be running after the restart: %+v", n, after2[n])
		}
	}
	if after2["arrun2"].InvocationID == before["arrun2"].InvocationID {
		t.Errorf("arrun2 was not restarted by the all-locations wave")
	}
	if after2["arrun1"].InvocationID == after1["arrun1"].InvocationID {
		t.Errorf("arrun1 was not restarted by the all-locations wave")
	}
	for _, after := range []map[string]unitState{after1, after2} {
		if after["arremoved"].InvocationID != before["arremoved"].InvocationID {
			t.Errorf("arremoved (not in the registry) was restarted")
		}
		if after["arstopped"].Active == "active" {
			t.Errorf("arstopped was started by the auto-restart: %+v", after["arstopped"])
		}
	}
}

// `psi-panel run-location <name>` is what every location's unit runs. With the
// real binary on a real Linux box (CI, as root), it must exec the right engine
// program with the right arguments, without needing panel.env.
func TestRealSystemdRunLocation(t *testing.T) {
	if os.Getenv("REGIONHOP_REAL_SYSTEMD") != "1" {
		t.Skip("REGIONHOP_REAL_SYSTEMD not set")
	}
	if _, err := os.Stat(psiphonBinary); err == nil {
		t.Skip("a real install is present; not touching it")
	}
	for _, d := range []string{coreDir, configsDir, dataDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(t.TempDir(), "args")
	fake := "#!/bin/sh\necho \"$0 $@\" > " + out + "\n"
	for _, bin := range []string{psiphonBinary, operaBinary} {
		if err := os.WriteFile(bin, []byte(fake), 0o755); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(bin)
	}
	reg := []Tunnel{
		{Name: "citest-ps", Region: "NL", SocksPort: 19990},
		{Name: "citest-op", Engine: "opera", Region: "EU", SocksPort: 19991},
		{Name: "citest-bad", Engine: "opera", Region: "NL", SocksPort: 19992},
	}
	if err := saveRegistry(registryPath, reg); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(registryPath)

	panel := filepath.Join(t.TempDir(), "psi-panel")
	if b, err := exec.Command("go", "build", "-o", panel, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, b)
	}
	for name, want := range map[string]string{
		"citest-ps": psiphonBinary + " -config " + configsDir + "/citest-ps.json",
		"citest-op": operaBinary + " -country EU -bind-address 127.0.0.1:19991 -socks-mode -verbosity 30",
	} {
		os.Remove(out)
		cmd := exec.Command(panel, "run-location", name)
		cmd.Env = []string{} // no panel.env, no PANEL_* variables
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, b)
		}
		got, _ := os.ReadFile(out)
		if strings.TrimSpace(string(got)) != want {
			t.Errorf("%s ran %q, want %q", name, strings.TrimSpace(string(got)), want)
		}
	}
	for _, name := range []string{"citest-bad", "citest-missing", "../x"} {
		if err := exec.Command(panel, "run-location", name).Run(); err == nil {
			t.Errorf("run-location %s should fail", name)
		}
	}
}

// runHola with a hola-proxy that behaves like one whose session Hola refused:
// the watchdog must stop it, wait, and report the refused session so that the
// unit restarts with a new one. (CI, as root; a stand-in program, not the real one.)
func TestRealSystemdHolaWatchdog(t *testing.T) {
	if os.Getenv("REGIONHOP_REAL_SYSTEMD") != "1" {
		t.Skip("REGIONHOP_REAL_SYSTEMD not set")
	}
	if _, err := os.Stat(holaBinary); err == nil {
		t.Skip("a real install is present; not touching it")
	}
	if err := os.MkdirAll(coreDir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nwhile true; do\n" +
		"echo 'PROXY   : 2026/12/18 15:30:52 handler.go:104: INFO     Request: 127.0.0.1:1 HTTP/1.1 CONNECT //example.com:443'\n" +
		"echo 'PROXY   : 2026/12/18 15:30:53 handler.go:49: ERROR    Can'\\''t satisfy CONNECT request: bad response from upstream proxy server: 407 Auth Failed suspicious'\n" +
		"sleep 0.2\ndone\n"
	if err := os.WriteFile(holaBinary, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(holaBinary)
	tun := Tunnel{Name: "citest-hola", Engine: "hola", Region: "US", SocksPort: 19993}
	dir := filepath.Join(dataDir, tun.Name)
	os.MkdirAll(dir, 0o755)
	defer os.RemoveAll(dir)
	old := holaBasePause
	holaBasePause = 200 * time.Millisecond
	defer func() { holaBasePause = old }()

	done := make(chan error, 1)
	go func() { done <- runHola(tun) }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "refused") {
			t.Fatalf("runHola returned %v, want a refused-session error", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the watchdog never stopped a session that fails every connection")
	}
	if b, err := os.ReadFile(filepath.Join(dir, "hola-restarts.json")); err != nil || !strings.Contains(string(b), `"count":1`) {
		t.Errorf("restart mark: %q %v", b, err)
	}
	if out, _ := exec.Command("pgrep", "-f", holaBinary).Output(); len(strings.TrimSpace(string(out))) > 0 {
		t.Errorf("the stand-in hola-proxy is still running: %s", out)
	}
}

// "Hola + WARP" registers a WARP account, starts Xray on a port of its own,
// waits until it accepts connections, then runs Hola told to go out through it.
// (CI, as root, with stand-in programs and a fake registration API; python3 is
// only used to make the fake Xray listen.)
func TestRealSystemdHolaWarpChain(t *testing.T) {
	if os.Getenv("REGIONHOP_REAL_SYSTEMD") != "1" {
		t.Skip("REGIONHOP_REAL_SYSTEMD not set")
	}
	for _, bin := range []string{holaBinary, warpBinary} {
		if _, err := os.Stat(bin); err == nil {
			t.Skip("a real install is present; not touching it")
		}
	}
	if err := os.MkdirAll(coreDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	fakeWarpAPI(t, false, &hits)
	warpProbeEndpoints = false // the stand-in Xray is not a real proxy
	defer func() { warpProbeEndpoints = true }()
	hwDir := filepath.Join(dataDir, "citest-hw")
	if err := os.MkdirAll(hwDir, 0o700); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(hwDir)

	tmp := t.TempDir()
	xrayArgs, holaArgsFile := filepath.Join(tmp, "xray-args"), filepath.Join(tmp, "hola-args")
	// The stand-in reads the port out of the config file it is given.
	xray := "#!/usr/bin/env python3\n" +
		"import sys, socket, time, json\n" +
		"open(" + strconv.Quote(xrayArgs) + ", 'w').write(' '.join(sys.argv[1:]))\n" +
		"p = json.load(open(sys.argv[sys.argv.index('-c') + 1]))['inbounds'][0]['port']\n" +
		"s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1); s.bind(('127.0.0.1', p)); s.listen(5)\n" +
		"open(" + strconv.Quote(xrayArgs+".port") + ", 'w').write(str(p))\n" +
		"time.sleep(600)\n"
	hola := "#!/bin/sh\necho \"$@\" > " + holaArgsFile + "\nexit 3\n"
	if err := os.WriteFile(warpBinary, []byte(xray), 0o755); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(warpBinary)
	if err := os.WriteFile(holaBinary, []byte(hola), 0o755); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(holaBinary)

	tun := Tunnel{Name: "citest-hw", Engine: "hola-warp", Region: "DE", SocksPort: 19994}
	done := make(chan error, 1)
	go func() { done <- runHola(tun) }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "hola-proxy exited") {
			t.Fatalf("runHola returned %v, want hola-proxy exited", err)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("the chain never reached Hola")
	}

	if hits.Load() != 1 {
		t.Errorf("WARP registrations = %d, want 1", hits.Load())
	}
	xa, _ := os.ReadFile(xrayArgs)
	port, _ := os.ReadFile(xrayArgs + ".port")
	ho, _ := os.ReadFile(holaArgsFile)
	if !strings.Contains(string(xa), "run -c ") {
		t.Errorf("xray was started with %q", xa)
	}
	// Hola must be told to go out through the very port Xray listens on.
	if !strings.Contains(string(ho), "-country de") || !strings.Contains(string(ho), "-proxy socks5h://127.0.0.1:"+string(port)) {
		t.Errorf("hola was started with %q, want it routed through xray's port %s", ho, port)
	}
	// Xray is stopped together with the location.
	for i := 0; i < 20; i++ {
		if out, _ := exec.Command("pgrep", "-f", warpBinary).Output(); len(strings.TrimSpace(string(out))) == 0 {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Error("the fake Xray is still running after the location ended")
}

// Stop disables the unit; Restart must enable it again, not only start it.
func TestRealSystemdRestartAfterStopEnables(t *testing.T) {
	if os.Getenv("REGIONHOP_REAL_SYSTEMD") != "1" {
		t.Skip("REGIONHOP_REAL_SYSTEMD not set")
	}
	const file = "/etc/systemd/system/psi-tunnel@.service"
	if _, err := os.Stat(file); err == nil {
		t.Skip("a real install is present; not touching it")
	}
	unit := "[Service]\nExecStart=/bin/sleep 300\n[Install]\nWantedBy=multi-user.target\n"
	if err := os.WriteFile(file, []byte(unit), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stopTunnel("citest-en")
		os.Remove(file)
		exec.Command("systemctl", "daemon-reload").Run()
	}()
	exec.Command("systemctl", "daemon-reload").Run()
	state := func() string {
		en, _ := runSystemctl("is-enabled", unitName("citest-en"))
		return strings.TrimSpace(en) + " " + tunnelStatus("citest-en")
	}
	for _, step := range []struct {
		name string
		do   func(string) error
		want string
	}{{"start", startTunnel, "enabled active"}, {"stop", stopTunnel, "disabled inactive"}, {"restart", restartTunnel, "enabled active"}} {
		if err := step.do("citest-en"); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if got := state(); got != step.want {
			t.Fatalf("after %s: %q, want %q", step.name, got, step.want)
		}
	}
}
