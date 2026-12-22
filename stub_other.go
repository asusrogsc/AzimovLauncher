//go:build !windows

// Permet de compiler et tester le cœur hors Windows (go test).
package main

import "os/exec"

func diskFree(dir string) (uint64, bool) { return 0, false }

func startConsoleApp(exe, dir string) error {
	cmd := exec.Command(exe)
	cmd.Dir = dir
	return cmd.Start()
}

func main() {}
