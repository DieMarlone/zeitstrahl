//go:build !windows

package main

import (
	"os"
	"syscall"
)

// neuStarten ersetzt den Prozess durch die neue Binary, Terminal und PID bleiben
func neuStarten(exe string) error {
	return syscall.Exec(exe, os.Args, append(os.Environ(), "ZEITSTRAHL_NEUSTART=1"))
}

func installiertStarten(exe string) error {
	return syscall.Exec(exe, []string{exe}, os.Environ())
}
