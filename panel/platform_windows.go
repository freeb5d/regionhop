//go:build windows

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// On Windows there is no systemd, journal or sudo: the panel itself runs the
// locations as child processes, restarts them when they exit and keeps their
// last log lines. runSystemctl below understands just the few systemctl
// commands the rest of the panel uses. The locations live as long as the panel.

// appDir is the folder psi-panel.exe is in: core, data and configs are next to it.
var appDir = func() string {
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	return filepath.ToSlash(filepath.Dir(exe))
}()

const (
	exeSuffix     = ".exe"
	canSelfUpdate = false // the update notice links to the download page instead
)

func refreshSudoersRule() error { return nil }

func triggerSelfUpdate() error {
	return errors.New("on Windows, download the new version from https://github.com/freeb5d/regionhop/releases/latest")
}

// ---- processes ----

const createNoWindow = 0x08000000

func childCommand(ctx context.Context, bin string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	return cmd
}

// execReplace stands in for Unix exec: it runs bin until it exits.
func execReplace(bin string, args []string) error {
	cmd := childCommand(context.Background(), bin, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(bin), err)
	}
	return fmt.Errorf("%s exited", filepath.Base(bin))
}

// killChildrenOnExit puts this process in a job object that ends with it.
// Children join the job, so however this process ends (killed included), the
// engines it started go too and free their ports.
func killChildrenOnExit() {
	var info struct { // JOBOBJECT_EXTENDED_LIMIT_INFORMATION
		PerProcessUserTimeLimit, PerJobUserTimeLimit int64
		LimitFlags                                   uint32
		MinimumWorkingSetSize, MaximumWorkingSetSize uintptr
		ActiveProcessLimit                           uint32
		Affinity                                     uintptr
		PriorityClass, SchedulingClass               uint32
		IOCounters                                   [6]uint64
		MemoryLimits                                 [4]uintptr
	}
	info.LimitFlags = 0x2000                    // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	const extendedLimitInformation = uintptr(9) // JobObjectExtendedLimitInformation
	k := syscall.NewLazyDLL("kernel32.dll")
	job, _, err := k.NewProc("CreateJobObjectW").Call(0, 0)
	if job == 0 {
		log.Printf("job object: %v", err)
		return
	}
	// The handle stays open on purpose: Windows closes it when this process ends.
	if ok, _, err := k.NewProc("SetInformationJobObject").Call(job, extendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); ok == 0 {
		log.Printf("job object: %v", err)
		return
	}
	self, _ := syscall.GetCurrentProcess()
	if ok, _, err := k.NewProc("AssignProcessToJobObject").Call(job, uintptr(self)); ok == 0 {
		log.Printf("job object: %v", err)
	}
}

// ---- units ----

const (
	unitLogLines     = 3000
	unitRestartPause = 5 * time.Second
)

type logLine struct {
	at    time.Time
	runID string
	text  string
}

type winUnit struct {
	op sync.Mutex // one start/stop at a time

	mu     sync.Mutex // everything below
	state  string
	runID  string
	cancel context.CancelFunc
	done   chan struct{}
	lines  []logLine
	pinned map[string]logLine // latest of the notices the status is read from
	buf    []byte
}

var (
	winUnitsMu sync.Mutex
	winUnits   = map[string]*winUnit{}
)

func winUnitFor(unit string) *winUnit {
	winUnitsMu.Lock()
	defer winUnitsMu.Unlock()
	u := winUnits[unit]
	if u == nil {
		u = &winUnit{state: "inactive"}
		winUnits[unit] = u
	}
	return u
}

// unitCommand is the program a unit runs. A variable so tests can replace it.
var unitCommand = func(ctx context.Context, unit string) (*exec.Cmd, error) {
	if unit == upstreamUnit {
		return childCommand(ctx, xrayBinary, "run", "-c", upstreamXrayConfig), nil
	}
	name, ok := locationOfUnit(unit)
	if !ok {
		return nil, fmt.Errorf("unknown unit %q", unit)
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return childCommand(ctx, exe, "run-location", name), nil
}

func locationOfUnit(unit string) (string, bool) {
	name, ok := strings.CutPrefix(strings.TrimSuffix(unit, ".service"), unitPrefix)
	return name, ok && validName(name)
}

// Write takes the unit's output.
func (u *winUnit) Write(p []byte) (int, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.buf = append(u.buf, p...)
	for {
		i := bytes.IndexByte(u.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		u.addLine(strings.TrimRight(string(u.buf[:i]), "\r"))
		u.buf = u.buf[i+1:]
	}
}

func (u *winUnit) addLine(text string) { // u.mu held
	l := logLine{time.Now(), u.runID, text}
	if len(u.lines) >= unitLogLines {
		u.lines = append(u.lines[:0], u.lines[unitLogLines/10:]...)
	}
	u.lines = append(u.lines, l)
	for _, n := range []string{"Tunnels", "ConnectedServerRegion"} {
		if strings.Contains(text, `"noticeType":"`+n+`"`) {
			u.pinned[n] = l
		}
	}
}

func (u *winUnit) start(unit string) {
	u.op.Lock()
	defer u.op.Unlock()
	u.startLocked(unit)
}

func (u *winUnit) startLocked(unit string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.cancel, u.done = cancel, make(chan struct{})
	u.beginRun()
	go u.run(ctx, unit, u.done)
}

func (u *winUnit) beginRun() { // u.mu held
	id := make([]byte, 16)
	rand.Read(id)
	u.state, u.runID, u.buf, u.pinned = "active", hex.EncodeToString(id), nil, map[string]logLine{}
	// Psiphon's own notice for "not connected": without it, the last run's
	// "connected" one would still count until this run reports something.
	u.addLine(fmt.Sprintf(`{"data":{"count":0},"noticeType":"Tunnels","timestamp":"%s"}`,
		time.Now().UTC().Format("2006-01-02T15:04:05.000Z")))
}

func (u *winUnit) run(ctx context.Context, unit string, done chan struct{}) {
	defer close(done)
	for {
		cmd, err := unitCommand(ctx, unit)
		if err == nil {
			cmd.Stdout, cmd.Stderr = u, u
			cmd.WaitDelay = 5 * time.Second
			err = cmd.Run() // also waits until everything it started has closed the log
		}
		u.mu.Lock()
		if ctx.Err() != nil {
			u.mu.Unlock()
			return
		}
		u.addLine(fmt.Sprintf("regionhop: stopped (%v), starting again in %v", err, unitRestartPause))
		u.state = "activating"
		u.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(unitRestartPause):
		}
		u.mu.Lock()
		u.beginRun()
		u.mu.Unlock()
	}
}

func (u *winUnit) stop() {
	u.op.Lock()
	defer u.op.Unlock()
	u.stopLocked()
}

// stopLocked returns once the processes are gone, so their port and files are free.
func (u *winUnit) stopLocked() {
	u.mu.Lock()
	cancel, done := u.cancel, u.done
	u.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-done
	u.mu.Lock()
	u.cancel, u.state = nil, "inactive"
	u.mu.Unlock()
}

// A location the user stopped has this file, so it stays stopped after the
// panel is started again. It goes with the location's data when removed.
func stoppedMark(unit string) string {
	name, _ := locationOfUnit(unit)
	return filepath.Join(dataDir, name, "stopped")
}

func runSystemctl(args ...string) (string, error) {
	switch args[0] {
	case "is-active":
		u := winUnitFor(args[1])
		u.mu.Lock()
		defer u.mu.Unlock()
		return u.state, nil
	case "is-enabled":
		if _, err := os.Stat(stoppedMark(args[1])); err == nil {
			return "disabled", nil
		}
		return "enabled", nil
	case "show": // show -p A -p B ... unit unit
		var b strings.Builder
		for i := 1; i < len(args); i++ {
			if args[i] == "-p" {
				i++
				continue
			}
			u := winUnitFor(args[i])
			u.mu.Lock()
			fmt.Fprintf(&b, "Id=%s\nActiveState=%s\nInvocationID=%s\n\n", args[i], u.state, u.runID)
			u.mu.Unlock()
		}
		return b.String(), nil
	}
	return "", fmt.Errorf("unsupported: %v", args)
}

func runSystemctlPrivileged(args ...string) (string, error) {
	unit := args[len(args)-1]
	if _, ok := locationOfUnit(unit); !ok && unit != upstreamUnit {
		return "", fmt.Errorf("unknown unit %q", unit)
	}
	u := winUnitFor(unit)
	switch args[0] {
	case "enable":
		if unit != upstreamUnit {
			os.Remove(stoppedMark(unit))
		}
		u.start(unit)
	case "disable":
		if unit != upstreamUnit {
			os.WriteFile(stoppedMark(unit), nil, 0o600)
		}
		u.stop()
	case "restart":
		u.op.Lock()
		defer u.op.Unlock()
		u.stopLocked()
		u.startLocked(unit)
	default:
		return "", fmt.Errorf("unsupported: %v", args)
	}
	return "", nil
}

// ---- logs ----

func tunnelLogs(name string, n int) (string, error) {
	u := winUnitFor(unitName(name))
	u.mu.Lock()
	defer u.mu.Unlock()
	var b strings.Builder
	for _, l := range u.lines[max(0, len(u.lines)-n):] {
		b.WriteString(l.at.Format("Jan 02 15:04:05 ") + l.text + "\n")
	}
	return b.String(), nil
}

func findRunLines(runID string, match func(logLine) bool) (string, error) {
	if runID == "" {
		return "", fmt.Errorf("no invocation id")
	}
	winUnitsMu.Lock()
	defer winUnitsMu.Unlock()
	for _, u := range winUnits {
		u.mu.Lock()
		if u.runID != runID {
			u.mu.Unlock()
			continue
		}
		defer u.mu.Unlock()
		var b strings.Builder
		for _, l := range u.pinned {
			if match(l) {
				b.WriteString(l.text + "\n")
			}
		}
		for _, l := range u.lines {
			if l.runID == runID && match(l) {
				b.WriteString(l.text + "\n")
			}
		}
		return b.String(), nil
	}
	return "", fmt.Errorf("run %s is over", runID)
}

func journalSince(invocationID string, t time.Time) (string, error) {
	return findRunLines(invocationID, func(l logLine) bool { return !l.at.Before(t) })
}

func journalGrep(invocationID, pattern string) string {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ""
	}
	out, _ := findRunLines(invocationID, func(l logLine) bool { return re.MatchString(l.text) })
	return out
}

// ---- certificate ----

// copyCertificate checks the pair and copies it to sslDir, answering in the
// words of install.sh's helper.
func copyCertificate(_ context.Context, certPath, keyPath string) ([]byte, error) {
	cert, err := os.ReadFile(certPath)
	if err != nil {
		return nil, err
	}
	key, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, err
	}
	pair, err := tls.X509KeyPair(cert, key)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, err
	}
	if time.Now().After(leaf.NotAfter) {
		return nil, errors.New("the certificate has expired")
	}
	if err := os.MkdirAll(sslDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(sslDir, "key.pem"), key, 0o600); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(sslDir, "cert.pem"), cert, 0o600); err != nil {
		return nil, err
	}
	return []byte(fmt.Sprintf("subject=%s\nnotAfter=%s\n", leaf.Subject, leaf.NotAfter.UTC().Format("Jan _2 15:04:05 2006 GMT"))), nil
}

// ---- startup ----

// preparePanel does what install.sh does on a server: folders, a password on
// the first run, and starting the locations.
func preparePanel() {
	for _, d := range []string{dataDir, configsDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			failStartup("cannot write to %s: %v (put the folder somewhere you can write, not in Program Files)", appDir, err)
		}
	}
	password, err := loadPanelEnv(appDir + "/panel.env")
	if err != nil {
		failStartup("panel.env: %v", err)
	}
	// A second copy would start every location again and fight over the ports.
	listen := envOr("PANEL_LISTEN", "127.0.0.1:8443")
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		failStartup("%v\nregionhop is probably running already: http://%s", err, listen)
	}
	ln.Close()

	fmt.Printf("\n  regionhop %s\n\n  Panel:    http://%s%s\n", CurrentVersion, listen, os.Getenv("PANEL_PATH_PREFIX"))
	if password != "" {
		fmt.Printf("  Password: %s\n\n  Write the password down: it is shown only this once.\n"+
			"  To get a new one, delete panel.env and start regionhop again.\n", password)
	}
	fmt.Print("\n  Keep this window open. Closing it stops every location.\n\n")

	if loadUpstream().Mode == upstreamV2Ray {
		winUnitFor(upstreamUnit).start(upstreamUnit)
	}
	list, err := loadRegistry(registryPath)
	if err != nil {
		failStartup("%v", err)
	}
	for _, t := range list {
		unit := unitName(t.Name)
		if en, _ := runSystemctl("is-enabled", unit); en == "enabled" {
			winUnitFor(unit).start(unit)
		}
	}
}

// loadPanelEnv sets the panel's settings from the KEY=VALUE file, creating it
// with a new random password (returned) if there is none.
func loadPanelEnv(path string) (password string, err error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if password, err = randomToken(12); err != nil {
			return "", err
		}
		hash, err := hashPassword(password)
		if err != nil {
			return "", err
		}
		secret := make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return "", err
		}
		b = []byte(fmt.Sprintf("PANEL_LISTEN=127.0.0.1:8443\nPANEL_ADMIN_HASH=%s\nPANEL_SESSION_SECRET=%s\n", hash, hex.EncodeToString(secret)))
		if err := os.WriteFile(path, b, 0o600); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && !strings.HasPrefix(k, "#") {
			if v2, err := strconv.Unquote(v); err == nil {
				v = v2
			}
			os.Setenv(k, v)
		}
	}
	portBase, portMax = parsePortRange(os.Getenv("SOCKS_PORT_RANGE")) // read before this file was
	return password, nil
}

// failStartup waits for Enter, or a window opened by a double click would
// close before the message can be read.
func failStartup(format string, args ...any) {
	fmt.Printf("\n"+format+"\n\nPress Enter to close.\n", args...)
	bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(1)
}
