package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

func main() {
	content, _ := json.Marshal(map[string]any{"pid": os.Getpid(), "arguments": os.Args[1:], "program": os.Args[0]})
	report := os.Getenv("PROGRAM_REPORT")
	if err := os.WriteFile(report+".part", content, 0o600); err != nil {
		os.Exit(4)
	}
	if err := os.Rename(report+".part", filepath.Clean(report)); err != nil {
		os.Exit(5)
	}
	if os.Getenv("PROGRAM_ENDS") == "" {
		time.Sleep(time.Hour)
	}
	os.Exit(7)
}
