package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func main() {
	directory := filepath.Dir(os.Args[0])
	switch {
	case exists(directory, "missing-library"):
		fmt.Fprintln(os.Stderr, "llama-server: error while loading shared libraries: libggml.so: cannot open shared object file")
		os.Exit(127)
	case exists(directory, "missing-cuda"):
		fmt.Fprintln(os.Stderr, "llama-server: error while loading shared libraries: libcublas.so.12: cannot open shared object file")
		os.Exit(127)
	case exists(directory, "hangs"):
		fmt.Println("waiting forever")
		time.Sleep(time.Hour)
	case len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "--help"):
		fmt.Println("fake server")
	default:
		os.Exit(2)
	}
}

func exists(directory string, name string) bool {
	_, err := os.Stat(filepath.Join(directory, name))
	return err == nil
}
