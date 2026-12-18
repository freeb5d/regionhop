//go:build !windows

package main

import (
	"os"
	"syscall"
)

// execReplace replaces this process with bin, keeping the environment, so the
// engine is the unit's main process (and what `ss` names as the listener).
func execReplace(bin string, args []string) error {
	return syscall.Exec(bin, append([]string{bin}, args...), os.Environ())
}
