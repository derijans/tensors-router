package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"
)

type installation struct {
	directory string
	version   string
}

func main() {
	if slices.Contains(os.Args, "--version") {
		fmt.Println("fake backend")
		return
	}
	directory := filepath.Dir(os.Args[0])
	installed := installation{directory: directory, version: filepath.Base(directory)}
	installed.recordLaunch()
	if installed.has("broken") || slices.Contains(os.Args, "--broken-setting") {
		os.Exit(3)
	}
	installed.waitWhile("hold-start")

	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", argument("--port", "--listen-port")))
	if err != nil {
		os.Exit(1)
	}
	fmt.Println("server is listening on", listener.Addr())
	_ = http.Serve(listener, installed.routes())
}

func (installed installation) routes() http.Handler {
	var loaded atomic.Bool
	startsWithoutModel := slices.Contains(os.Args, "--admin")
	loaded.Store(!startsWithoutModel)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/admin/reload_config", func(w http.ResponseWriter, _ *http.Request) {
		loaded.Store(true)
		fmt.Println("Load Text Model OK: True")
		writeJSON(w, map[string]any{"success": true})
	})
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, _ *http.Request) {
		model := "inactive"
		if loaded.Load() {
			model = installed.version
		}
		writeJSON(w, map[string]any{"data": []map[string]string{{"id": model}}})
	})
	mux.HandleFunc("GET /sdapi/v1/sd-models", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, []map[string]string{{"model_name": installed.version}})
	})
	mux.HandleFunc("POST /", func(w http.ResponseWriter, _ *http.Request) {
		installed.mark("answering")
		installed.waitWhile("hold-requests")
		writeJSON(w, map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "served by " + installed.version}}},
			"images":  []string{"served by " + installed.version},
		})
	})
	mux.HandleFunc("GET /", func(http.ResponseWriter, *http.Request) {})
	return mux
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func (installed installation) recordLaunch() {
	launches, err := os.OpenFile(filepath.Join(filepath.Dir(installed.directory), "launches.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		os.Exit(4)
	}
	defer launches.Close()
	fmt.Fprintln(launches, installed.version)
}

func (installed installation) has(marker string) bool {
	_, err := os.Stat(filepath.Join(installed.directory, marker))
	return err == nil
}

func (installed installation) mark(marker string) {
	_ = os.WriteFile(filepath.Join(installed.directory, marker), nil, 0o600)
}

func (installed installation) waitWhile(marker string) {
	for installed.has(marker) {
		time.Sleep(5 * time.Millisecond)
	}
}

func argument(names ...string) string {
	for index, value := range os.Args[:len(os.Args)-1] {
		if slices.Contains(names, value) {
			return os.Args[index+1]
		}
	}
	return ""
}
