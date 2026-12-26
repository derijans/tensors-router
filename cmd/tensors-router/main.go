package main

import (
	"fmt"
	"io"
	"log"
	"os"

	"tensors-router/internal/buildinfo"
	"tensors-router/internal/config"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return usage()
	}

	switch args[0] {
	case "serve":
		return runServe(args[1:])
	case "download":
		return runDownload(args[1:])
	case "benchmark":
		return runBenchmark(args[1:])
	case "security":
		return runSecurity(args[1:])
	case "version":
		fmt.Println(buildinfo.Current())
		return nil
	case "-h", "--help", "help":
		return usage()
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func configuredLoggers(mode string) (*log.Logger, *log.Logger) {
	discard := log.New(io.Discard, "", 0)
	switch mode {
	case config.LoggingModeNormal:
		return log.Default(), log.Default()
	case config.LoggingModeStartupOnly:
		return log.Default(), discard
	default:
		return discard, discard
	}
}

func usage() error {
	fmt.Println("usage:")
	fmt.Println("  tensors-router serve --config config.yaml")
	fmt.Println("  tensors-router download --config config.yaml")
	fmt.Println("  tensors-router benchmark --model model-id")
	fmt.Println("  tensors-router security <token|cert|ca|trust-bundle> ... --config config.yaml")
	fmt.Println("  tensors-router version")
	return nil
}
