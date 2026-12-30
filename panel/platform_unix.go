//go:build !windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// Everything regionhop asks of the operating system. On a server that is
// systemd, journald and a few root helpers reached through sudo (installed by
// install.sh); platform_windows.go does the same jobs inside the panel.

const (
	appDir        = "/opt/psi-panel"
	exeSuffix     = ""
	canSelfUpdate = true
)

func killChildrenOnExit() {} // systemd kills everything a unit started
func preparePanel()       {} // install.sh did

func runSystemctl(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "systemctl", args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// runSystemctlPrivileged is for the mutating calls (enable/disable/restart)
// that require root: the panel runs as the unprivileged psipanel user, so
// these go through `sudo -n`, authorized by a narrowly-scoped NOPASSWD
// sudoers rule (see install.sh's setup_sudo_control()) limited to exactly
// the psi-tunnel@*.service and psi-panel.service units. `-n` makes sudo
// fail fast with a clear error instead of hanging if that rule is missing.
func runSystemctlPrivileged(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	fullArgs := append([]string{"-n", "systemctl"}, args...)
	cmd := exec.CommandContext(ctx, "sudo", fullArgs...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// sudoersRefreshScript regenerates /etc/sudoers.d/regionhop-psipanel from
// the current tunnel registry — see install.sh's
// install_sudoers_refresh_script for what it actually does and why:
// listing each location's exact unit name rather than a psi-tunnel@*
// wildcard, since some sudo builds reject any wildcard in a Cmnd_Alias
// outright. Triggered here whenever a location is added or removed, so a
// newly-added location's own control permission exists before startTunnel
// is called for it, and a removed one's is dropped again.
const sudoersRefreshScript = "/opt/regionhop-admin/refresh-sudoers.sh"

func refreshSudoersRule() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sudo", "-n", sudoersRefreshScript)
	out, err := cmd.CombinedOutput()
	return wrapErr(string(out), err)
}

// Deliberately outside /opt/psi-panel: that whole tree is owned by the
// unprivileged psipanel user this process runs as, and directory-write
// permission (not file permission) is what governs delete/replace — a
// root-owned, mode-0700 script sitting in a psipanel-owned directory could
// still be swapped out by psipanel for arbitrary content that sudo would
// then run as root unchanged. /opt/regionhop-admin is root-owned and
// mode 0700, so psipanel can't even list or enter it, let alone touch this
// file — see install.sh's install_self_update_script for the write side.
const selfUpdateScript = "/opt/regionhop-admin/self-update.sh"

// triggerSelfUpdate kicks off the update in the background and returns
// immediately: the update flow restarts psi-panel itself partway through,
// which would otherwise cut off the HTTP response mid-request. Output goes
// to a log file (not the panel's own stdout/journal, which is about to
// vanish along with this process) so a failure is diagnosable afterward via
// `psictl panel-logs` or by reading the file directly.
func triggerSelfUpdate() error {
	logPath := dataDir + "/update.log"
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	cmd := exec.Command("sudo", "-n", selfUpdateScript)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return err
	}
	go func() {
		cmd.Wait()
		logFile.Close()
	}()
	return nil
}

func tunnelLogs(name string, lines int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "journalctl", "-u", unitName(name), "-n", fmt.Sprintf("%d", lines), "--no-pager")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// journalSince returns the lines a run has logged since t.
func journalSince(invocationID string, t time.Time) (string, error) {
	if invocationID == "" {
		return "", fmt.Errorf("no invocation id")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "journalctl", "_SYSTEMD_INVOCATION_ID="+invocationID,
		"--since", fmt.Sprintf("@%d", t.Unix()), "-o", "cat", "--no-pager").Output()
	return string(out), err
}

// journalGrep runs a newest-first, few-match search limited to one run.
func journalGrep(invocationID, pattern string) string {
	if invocationID == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "journalctl",
		"_SYSTEMD_INVOCATION_ID="+invocationID,
		"--grep", pattern, "-r", "-n", "3", "--no-pager").CombinedOutput()
	if err != nil {
		return ""
	}
	return string(out)
}

const sslInstallScript = "/opt/regionhop-admin/install-cert.sh"

// copyCertificate has the root helper validate the pair and copy it to sslDir.
func copyCertificate(ctx context.Context, certPath, keyPath string) ([]byte, error) {
	return exec.CommandContext(ctx, "sudo", "-n", sslInstallScript, certPath, keyPath).CombinedOutput()
}

// execReplace replaces this process with bin, keeping the environment, so the
// engine is the unit's main process (and what `ss` names as the listener).
func execReplace(bin string, args []string) error {
	return syscall.Exec(bin, append([]string{bin}, args...), os.Environ())
}
