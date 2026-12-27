package backendwrapper

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"tensors-router/internal/processcontrol"
)

const eventTimeout = 30 * time.Second

var (
	programsFolder string
	buildPrograms  = sync.OnceValue(func() error {
		folder, err := os.MkdirTemp("", "tensors-router-wrapper-")
		if err != nil {
			return err
		}
		programsFolder = folder
		for _, name := range []string{"fakewrapper", "fakeprogram"} {
			if output, err := exec.Command("go", "build", "-o", filepath.Join(folder, name+".exe"), "./testdata/"+name).CombinedOutput(); err != nil {
				return fmt.Errorf("build %s: %w: %s", name, err, output)
			}
		}
		return nil
	})
)

func TestMain(m *testing.M) {
	code := m.Run()
	if programsFolder != "" {
		_ = os.RemoveAll(programsFolder)
	}
	os.Exit(code)
}

type programReport struct {
	PID       int      `json:"pid"`
	Arguments []string `json:"arguments"`
	Program   string   `json:"program"`
}

type wrappedRun struct {
	command  *exec.Cmd
	finished chan error
	report   programReport
}

func startWrapped(t *testing.T, arguments []string, environment ...string) wrappedRun {
	t.Helper()
	if err := buildPrograms(); err != nil {
		t.Fatal(err)
	}
	reportPath := filepath.Join(t.TempDir(), "report.json")
	launch := Launch{
		WrapperPath: filepath.Join(programsFolder, "fakewrapper.exe"),
		Program:     filepath.Join(programsFolder, "fakeprogram.exe"),
		Arguments:   arguments,
		Environment: append(append(os.Environ(), "PROGRAM_REPORT="+reportPath), environment...),
	}
	command, err := launch.Command()
	if err != nil {
		t.Fatal(err)
	}
	command.Stdout, command.Stderr = io.Discard, writerOnly{io.Discard}
	endLeftovers, err := launch.Start(command, processcontrol.Options{HideWindow: true, TerminateWithParent: true})
	if err != nil {
		t.Fatal(err)
	}
	run := wrappedRun{command: command, finished: make(chan error, 1)}
	go func() {
		err := command.Wait()
		endLeftovers()
		run.finished <- err
	}()
	t.Cleanup(func() { _ = processcontrol.Kill(command) })
	run.report = awaitReport(t, reportPath)
	return run
}

type writerOnly struct{ io.Writer }

func awaitReport(t *testing.T, path string) programReport {
	t.Helper()
	for deadline := time.Now().Add(eventTimeout); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		content, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var report programReport
		if err := json.Unmarshal(content, &report); err != nil {
			t.Fatal(err)
		}
		return report
	}
	t.Fatal("the backend program was not started")
	return programReport{}
}

func expectEnded(t *testing.T, pid int) {
	t.Helper()
	for deadline := time.Now().Add(eventTimeout); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if !processIsRunning(pid) {
			return
		}
	}
	t.Fatalf("the backend program %d is still running", pid)
}

func TestTheWrapperGetsTheSameArgumentsAndTheSelectedProgram(t *testing.T) {
	arguments := []string{"--model", `C:\models\a "quoted" name.gguf`, "", "100%PATH%", "a&b|c>d", "$HOME `id` $(id)", "line\nbreak", `trailing\`}
	run := startWrapped(t, arguments, "PROGRAM_ENDS=1")
	if !slices.Equal(run.report.Arguments, arguments) {
		t.Fatalf("arguments = %q, want %q", run.report.Arguments, arguments)
	}
	if want := filepath.Join(programsFolder, "fakeprogram.exe"); run.report.Program != want {
		t.Fatalf("program = %q, want %q", run.report.Program, want)
	}
	if err := <-run.finished; run.command.ProcessState.ExitCode() != 7 {
		t.Fatalf("the wrapper ended with %v", err)
	}
}

func TestStoppingAWrapperEndsTheProgramThatItStarted(t *testing.T) {
	run := startWrapped(t, nil)
	if err := processcontrol.Stop(context.Background(), run.command, run.finished, 10*time.Second, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	expectEnded(t, run.report.PID)
}

func TestAWrapperThatEndsTakesItsProgramWithIt(t *testing.T) {
	for name, environment := range map[string][]string{
		"output still open": {"WRAPPER_LEAVES_PROGRAM_BEHIND=1"},
		"output discarded":  {"WRAPPER_LEAVES_PROGRAM_BEHIND=1", "WRAPPER_DISCARDS_OUTPUT=1"},
	} {
		t.Run(name, func(t *testing.T) {
			run := startWrapped(t, nil, environment...)
			select {
			case err := <-run.finished:
				if run.command.ProcessState.ExitCode() != 0 {
					t.Fatalf("the wrapper ended with %v", err)
				}
			case <-time.After(eventTimeout):
				t.Fatal("the end of the wrapper was not noticed")
			}
			expectEnded(t, run.report.PID)
		})
	}
}

func TestWithoutAWrapperTheProgramIsStartedDirectly(t *testing.T) {
	launch := Launch{Program: "llama-server", Arguments: []string{"--port", "1"}, Environment: []string{"A=B"}}
	command, err := launch.Command()
	if err != nil || !slices.Equal(command.Args, []string{"llama-server", "--port", "1"}) || !slices.Equal(command.Env, []string{"A=B"}) {
		t.Fatalf("command = %q with %q (%v)", command.Args, command.Env, err)
	}
}
