package main

import (
	"os"
	"os/exec"
	"time"
)

func waitForFile(path string) {
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func main() {
	program := exec.Command(os.Getenv("TENSORS_ROUTER_BACKEND_PROGRAM"), os.Args[1:]...)
	program.Stdout, program.Stderr = os.Stdout, os.Stderr
	if os.Getenv("WRAPPER_DISCARDS_OUTPUT") != "" {
		program.Stdout, program.Stderr = nil, nil
	}
	if err := program.Start(); err != nil {
		os.Exit(9)
	}
	if os.Getenv("WRAPPER_LEAVES_PROGRAM_BEHIND") != "" {
		waitForFile(os.Getenv("PROGRAM_REPORT"))
		return
	}
	_ = program.Wait()
	os.Exit(program.ProcessState.ExitCode())
}
