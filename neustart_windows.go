package main

import (
	"errors"
	"os"
	"os/exec"
)

// neuStarten: Windows kennt kein exec, also die neue Binary im selben Konsolenfenster starten und auf sie warten
func neuStarten(exe string) error {
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), "ZEITSTRAHL_NEUSTART=1")
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		os.Exit(ee.ExitCode())
	}
	if err != nil {
		return err
	}
	os.Exit(0)
	return nil
}

// installiertStarten öffnet ein eigenes Konsolenfenster, das Setup-Fenster darf sich schließen
func installiertStarten(exe string) error {
	return exec.Command("cmd", "/c", "start", "", exe).Start()
}
