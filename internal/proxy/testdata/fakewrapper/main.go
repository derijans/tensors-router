package main

import (
	"fmt"
	"os"
	"os/exec"
)

func main() {
	program := os.Getenv("TENSORS_ROUTER_BACKEND_PROGRAM")
	if err := record(os.Args[0]+".log", program); err != nil {
		os.Exit(8)
	}
	backend := exec.Command(program, os.Args[1:]...)
	backend.Stdout, backend.Stderr = os.Stdout, os.Stderr
	if err := backend.Run(); err != nil {
		os.Exit(9)
	}
}

func record(path string, program string) error {
	log, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	_, err = fmt.Fprintln(log, program)
	return err
}
