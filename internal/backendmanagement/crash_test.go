package backendmanagement

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"

	"tensors-router/internal/backendinventory"
)

const (
	crashStepVariable      = "BACKENDMANAGEMENT_CRASH_STEP"
	crashDirectoryVariable = "BACKENDMANAGEMENT_CRASH_DIRECTORY"
	crashProgramVariable   = "BACKENDMANAGEMENT_CRASH_PROGRAM"
	crashedExitCode        = 9
	notCrashedExitCode     = 10
)

type crashingInstall struct {
	step      Step
	directory string
	program   string
}

func requestedCrash() (crashingInstall, bool) {
	step, requested := os.LookupEnv(crashStepVariable)
	return crashingInstall{step: Step(step), directory: os.Getenv(crashDirectoryVariable), program: os.Getenv(crashProgramVariable)}, requested
}

func (crash crashingInstall) run() {
	program, err := os.ReadFile(crash.program)
	if err != nil {
		panic(err)
	}
	node, err := startNode(crash.directory, nodeConfig(crash.directory))
	if err != nil {
		panic(err)
	}
	node.manager.operations.enterStep = func(step Step) {
		if step == crash.step {
			os.Exit(crashedExitCode)
		}
	}
	operation, err := node.manager.Install(uploadOf("crashed", contentPayload("llama-server.exe", program)))
	if err != nil {
		panic(err)
	}
	_ = operation.Wait(context.Background())
	os.Exit(notCrashedExitCode)
}

func crashDuringInstall(t *testing.T, directory string, step Step) {
	t.Helper()
	program := directory + "/fake-program"
	writeProgram(t, program, fakeServerProgram(t))
	command := exec.Command(os.Args[0])
	command.Env = append(os.Environ(), crashStepVariable+"="+string(step), crashDirectoryVariable+"="+directory, crashProgramVariable+"="+program)
	output, err := command.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != crashedExitCode {
		t.Fatalf("the child did not stop at %s: %v\n%s", step, err, output)
	}
}

func TestNothingHalfInstalledSurvivesACrash(t *testing.T) {
	for _, step := range []Step{StepReceiving, StepUnpacking, StepCheckingProgram, StepHashing, StepFinishing, StepRecording} {
		t.Run(string(step), func(t *testing.T) {
			t.Parallel()
			directory := t.TempDir()
			first := newNode(t, directory)
			first.enable(t)
			kept := first.install(t, "kept")
			crashDuringInstall(t, directory, step)

			node := first.restarted(t)
			event := node.expectNewestEvent(t, backendinventory.ActionInstall, backendinventory.ResultFailed)
			if event.Detail != errInterrupted.Error() {
				t.Errorf("event detail = %q", event.Detail)
			}
			if files := node.filesBelowManagementDir(t); len(files) != 1 {
				t.Errorf("files = %v, want only the kept installation", files)
			}
			history, err := node.inventory.Read().Installations(t.Context())
			if err != nil || len(history) != 1 || history[0].ID != kept.ID {
				t.Fatalf("history = %+v (%v)", history, err)
			}
			node.activate(t, kept)
			node.install(t, "after the crash")
		})
	}
}

func TestACrashAfterRecordingKeepsTheInstallation(t *testing.T) {
	directory := t.TempDir()
	first := newNode(t, directory)
	first.enable(t)
	crashDuringInstall(t, directory, StepCleaningUp)

	node := first.restarted(t)
	node.expectNewestEvent(t, backendinventory.ActionInstall, backendinventory.ResultSucceeded)
	history, err := node.inventory.Read().Installations(t.Context())
	if err != nil || len(history) != 1 {
		t.Fatalf("history = %+v (%v)", history, err)
	}
	if files := node.filesBelowManagementDir(t); len(files) != 1 {
		t.Fatalf("files = %v, want only the installed program", files)
	}
	node.activate(t, history[0])
}

func TestADeletionThatWasInterruptedIsFinishedAtTheNextStart(t *testing.T) {
	for _, alreadyInTrash := range []bool{false, true} {
		node := newEnabledNode(t)
		installation := node.install(t, "b1")
		if err := node.manager.setFileState(t.Context(), installation, backendinventory.FilesDeleting); err != nil {
			t.Fatal(err)
		}
		if alreadyInTrash {
			folders, err := node.manager.directory.Open()
			if err != nil {
				t.Fatal(err)
			}
			if err := folders.MoveToTrash(installation); err != nil {
				t.Fatal(err)
			}
			folders.Close()
		}

		node = node.restarted(t)
		node.expectState(t, installation, backendinventory.FilesDeleted)
		node.expectNewestEvent(t, backendinventory.ActionDeleteFiles, backendinventory.ResultSucceeded)
		node.expectNoFilesLeft(t)
	}
}
