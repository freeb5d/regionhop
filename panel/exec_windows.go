//go:build windows

package main

import "errors"

func execReplace(bin string, args []string) error {
	return errors.New("run-location is only supported on Linux")
}
