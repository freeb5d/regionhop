//go:build windows

package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test binary stand in for a location ("parent") and the
// engine it starts ("engine", which holds the location's port).
func TestMain(m *testing.M) {
	switch addr := os.Getenv("REGIONHOP_TEST_ADDR"); os.Getenv("REGIONHOP_TEST_ROLE") {
	case "parent":
		killChildrenOnExit()
		os.Setenv("REGIONHOP_TEST_ROLE", "engine")
		execReplace(os.Args[0], nil)
		os.Exit(1)
	case "engine":
		if _, err := net.Listen("tcp", addr); err != nil {
			os.Exit(1)
		}
		os.Stderr.WriteString(`{"data":{"serverRegion":"NL"},"noticeType":"ConnectedServerRegion","timestamp":"2099-01-01T00:00:00.000Z"}` + "\n")
		os.Stderr.WriteString(`{"data":{"count":1},"noticeType":"Tunnels","timestamp":"2099-01-01T00:00:00.000Z"}` + "\n")
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestWindowsUnits(t *testing.T) {
	oldData, oldCmd := dataDir, unitCommand
	defer func() { dataDir, unitCommand = oldData, oldCmd }()
	dataDir = t.TempDir()
	os.MkdirAll(filepath.Join(dataDir, "win-a"), 0o700)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	unitCommand = func(ctx context.Context, _ string) (*exec.Cmd, error) {
		cmd := childCommand(ctx, os.Args[0])
		cmd.Env = append(os.Environ(), "REGIONHOP_TEST_ROLE=parent", "REGIONHOP_TEST_ADDR="+addr)
		return cmd, nil
	}
	listening := func() bool {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			c.Close()
		}
		return err == nil
	}
	state := func() (tunnelInfo, string) {
		invalidateNoticeCache("win-a")
		st := loadUnitStates([]string{"win-a"})["win-a"]
		return tunnelStatusInfo("win-a", st), st.InvocationID
	}
	waitActive := func() string {
		t.Helper()
		for i := 0; i < 100; i++ {
			if info, id := state(); info.State == "active" && info.Region == "NL" && listening() {
				return id
			}
			time.Sleep(100 * time.Millisecond)
		}
		logs, _ := tunnelLogs("win-a", 50)
		t.Fatalf("never became active; log:\n%s", logs)
		return ""
	}

	if err := startTunnel("win-a"); err != nil {
		t.Fatal(err)
	}
	defer stopTunnel("win-a")
	first := waitActive()
	if err := restartTunnel("win-a"); err != nil {
		t.Fatal(err)
	}
	if second := waitActive(); second == first {
		t.Error("a restart kept the old run id")
	}
	if err := stopTunnel("win-a"); err != nil {
		t.Fatal(err)
	}
	if listening() {
		t.Error("the engine outlived its location")
	}
	if info, _ := state(); info.State != "inactive" {
		t.Errorf("state after stop = %q", info.State)
	}
	if en, _ := runSystemctl("is-enabled", unitName("win-a")); en != "disabled" {
		t.Errorf("a stopped location would come back at the next start: %q", en)
	}
	if err := restartTunnel("win-a"); err != nil { // the dashboard's only way to start it again
		t.Fatal(err)
	}
	waitActive()
	if en, _ := runSystemctl("is-enabled", unitName("win-a")); en != "enabled" {
		t.Errorf("after starting it again: %q", en)
	}
}

func TestWindowsPanelEnv(t *testing.T) {
	for _, k := range []string{"PANEL_LISTEN", "PANEL_ADMIN_HASH", "PANEL_SESSION_SECRET"} {
		t.Setenv(k, "")
	}
	path := filepath.Join(t.TempDir(), "panel.env")
	pw, err := loadPanelEnv(path)
	if err != nil || pw == "" {
		t.Fatalf("first run: %q, %v", pw, err)
	}
	if !checkPassword(os.Getenv("PANEL_ADMIN_HASH"), pw) || len(os.Getenv("PANEL_SESSION_SECRET")) != 64 {
		t.Error("the new password or secret is not usable")
	}
	if again, err := loadPanelEnv(path); again != "" || err != nil {
		t.Errorf("second run: %q, %v", again, err)
	}
	if b, _ := os.ReadFile(path); strings.Contains(string(b), pw) {
		t.Error("the password is stored in clear")
	}
}
