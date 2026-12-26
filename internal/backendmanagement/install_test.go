package backendmanagement

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"debug/pe"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"strings"
	"testing"

	"tensors-router/internal/backendarchive/archivetest"
	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendinventory/programtest"
	"tensors-router/internal/backendkind"
)

func TestASecondVersionLeavesTheFirstUntouched(t *testing.T) {
	node := newEnabledNode(t)
	first := node.install(t, "b1")
	before := contentsOf(t, node.folderOf(first))
	second := node.install(t, "b1")
	if first.Folder == second.Folder {
		t.Fatalf("both installations use %s", first.Folder)
	}
	if after := contentsOf(t, node.folderOf(first)); !maps.Equal(before, after) {
		t.Fatal("the folder of the first installation changed")
	}
}

func TestInstallingDoesNotActivate(t *testing.T) {
	node := newEnabledNode(t)
	node.install(t, "b1")
	if selected, err := node.manager.Selections()[backendkind.LlamaServer].Current(); err == nil {
		t.Fatalf("%+v was selected without being activated", selected)
	}
}

func TestInstallAndUseIsOneOperation(t *testing.T) {
	node := newEnabledNode(t)
	request := uploadOf("b1", contentPayload("llama-server", fakeServerProgram(t)))
	request.Activate = true
	installation := node.installPayload(t, request)
	node.expectActive(t, installation)
	node.expectNewestEvent(t, backendinventory.ActionActivate, backendinventory.ResultSucceeded)
}

func TestArchivesKeepTheirLayoutAndLibraries(t *testing.T) {
	node := newEnabledNode(t)
	program := "release/build/bin/llama-server" + programSuffix()
	entries := []archivetest.Entry{{Name: "release/README.md", Content: "read me"}, {Name: program, Content: string(fakeServerProgram(t))}, {Name: "release/build/bin/ggml.dll", Content: "library"}}
	for name, content := range map[string][]byte{"b1.zip": archivetest.Zip(t, entries...), "b1.tar.gz": archivetest.TarGz(t, entries...)} {
		installation := node.installPayload(t, uploadOf("b1", contentPayload(name, content)))
		if installation.Executable != program {
			t.Errorf("%s: executable = %s, want %s", name, installation.Executable, program)
		}
		if installed := contentsOf(t, node.folderOf(installation)); len(installed) != 3 {
			t.Errorf("%s: installed files = %d, want 3", name, len(installed))
		}
		node.activate(t, installation)
	}
}

func foreignProgram() []byte {
	if programSuffix() == "" {
		return programtest.Windows(pe.IMAGE_FILE_MACHINE_AMD64, pe.IMAGE_FILE_EXECUTABLE_IMAGE)
	}
	return programtest.ELF(elf.EM_X86_64, elf.ET_EXEC)
}

func TestUnusablePayloadsLeaveNothingButAnEvent(t *testing.T) {
	program := fakeServerProgram(t)
	digest := sha256.Sum256(program)
	tests := []struct {
		name    string
		payload Payload
		refusal string
	}{
		{"program for another system", contentPayload("llama-server", foreignProgram()), "built for"},
		{"text named exe", contentPayload("llama-server.exe", []byte("just some text")), "not a program"},
		{"empty file", Payload{FileName: "llama-server", Open: contentPayload("", nil).Open}, "empty"},
		{"wrong checksum", Payload{FileName: "llama-server", SHA256: strings.Repeat("0", 64), Open: contentPayload("", program).Open}, hex.EncodeToString(digest[:])},
		{"shorter than announced", Payload{FileName: "llama-server", SizeBytes: int64(len(program)) + 1, Open: contentPayload("", program).Open}, "instead of the announced"},
		{"longer than announced", Payload{FileName: "llama-server", SizeBytes: int64(len(program)) - 1, Open: contentPayload("", program).Open}, "larger than the allowed"},
		{"archive without the program", contentPayload("b1.zip", archivetest.Zip(t, archivetest.Entry{Name: "readme.txt", Content: "text"})), "does not contain llama-server"},
		{"archive that leaves its folder", contentPayload("b1.zip", archivetest.Zip(t, archivetest.Entry{Name: "../llama-server.exe", Content: string(program)})), "safe relative path"},
		{"damaged archive", contentPayload("b1.zip", []byte("not a zip")), "read the backend archive"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			node := newEnabledNode(t)
			err := node.tryInstall(t, uploadOf("b1", test.payload))
			if err == nil || !strings.Contains(err.Error(), test.refusal) {
				t.Fatalf("got %v, want a refusal with %q", err, test.refusal)
			}
			event := node.expectNewestEvent(t, backendinventory.ActionInstall, backendinventory.ResultFailed)
			if !strings.Contains(event.Detail, test.refusal) {
				t.Errorf("event detail %q does not say why", event.Detail)
			}
			node.expectNoFilesLeft(t)
			if history, err := node.inventory.Read().Installations(t.Context()); err != nil || len(history) != 0 {
				t.Errorf("history = %+v (%v)", history, err)
			}
		})
	}
}

func TestDownloadsWithoutAChecksumAreRefusedBeforeTheyStart(t *testing.T) {
	node := newEnabledNode(t)
	request := uploadOf("b1", Payload{FileName: "llama.zip", Open: func(context.Context) (io.ReadCloser, error) {
		t.Error("the download was started")
		return nil, errors.New("unexpected")
	}})
	request.Provenance = backendinventory.Provenance{Origin: backendinventory.OriginLink, Trust: backendinventory.TrustOperatorChecksum, SourceURL: "https://example.com/llama.zip"}
	var invalid *InvalidRequestError
	if err := node.tryInstall(t, request); !errors.As(err, &invalid) {
		t.Fatalf("got %v, want an invalid request", err)
	}
	if _, exists := node.manager.LatestOperation(backendkind.LlamaServer); exists {
		t.Fatal("a refused request became an operation")
	}
}

func meterRunningLow(measurements ...int64) backendinventory.SpaceMeter {
	return func(string) (int64, bool, error) {
		available := measurements[0]
		if len(measurements) > 1 {
			measurements = measurements[1:]
		}
		return available, true, nil
	}
}

func TestAFullDiskLeavesNoFilesBehind(t *testing.T) {
	const plenty = 1 << 40
	program := string(fakeServerProgram(t))
	archive := archivetest.Zip(t, archivetest.Entry{Name: "llama-server" + programSuffix(), Content: program}, archivetest.Entry{Name: "zeros", Content: strings.Repeat("0", 1<<20)})
	unpacked := int64(len(program) + 1<<20)
	understated := archivetest.TarGz(t, archivetest.Entry{Name: "llama-server" + programSuffix(), Content: program})

	t.Run("before receiving", func(t *testing.T) {
		node := newEnabledNode(t)
		node.manager.measureSpace = meterRunningLow(int64(len(archive)))
		request := uploadOf("b1", contentPayload("b1.zip", archive))
		request.Payload.Open = func(context.Context) (io.ReadCloser, error) {
			t.Error("the file was received although it does not fit")
			return nil, errors.New("unexpected")
		}
		expectDiskFull(t, node, node.tryInstall(t, request))
	})
	t.Run("before unpacking", func(t *testing.T) {
		node := newEnabledNode(t)
		node.manager.measureSpace = meterRunningLow(plenty, unpacked)
		expectDiskFull(t, node, node.tryInstall(t, uploadOf("b1", contentPayload("b1.zip", archive))))
	})
	t.Run("while receiving a file of unknown size", func(t *testing.T) {
		node := newEnabledNode(t)
		node.manager.measureSpace = meterRunningLow(1000)
		request := uploadOf("b1", contentPayload("b1.tar.gz", understated))
		request.Payload.SizeBytes = 0
		if err := node.tryInstall(t, request); err == nil || !strings.Contains(err.Error(), "larger than the allowed 1000 bytes") {
			t.Fatalf("got %v, want the file to stop at the free space", err)
		}
		node.expectNoFilesLeft(t)
	})
}

func expectDiskFull(t *testing.T, node *node, err error) {
	t.Helper()
	var full *backendinventory.NotEnoughSpaceError
	if !errors.As(err, &full) {
		t.Fatalf("got %v, want too little space", err)
	}
	node.expectNoFilesLeft(t)
	node.expectNewestEvent(t, backendinventory.ActionInstall, backendinventory.ResultFailed)
}

func withWrongChecksumOfLastEntry(t *testing.T, archive []byte) []byte {
	t.Helper()
	const checksumOffset = 16
	lastCentralHeader := bytes.LastIndex(archive, []byte("PK\x01\x02"))
	if lastCentralHeader < 0 {
		t.Fatal("the archive has no central directory")
	}
	damaged := bytes.Clone(archive)
	damaged[lastCentralHeader+checksumOffset] ^= 1
	return damaged
}

func TestUnpackingThatFailsAfterTheProgramLeavesNoFilesBehind(t *testing.T) {
	node := newEnabledNode(t)
	archive := archivetest.Zip(t, archivetest.Entry{Name: "llama-server" + programSuffix(), Content: string(fakeServerProgram(t))}, archivetest.Entry{Name: "library", Content: "library"})
	err := node.tryInstall(t, uploadOf("b1", contentPayload("b1.zip", withWrongChecksumOfLastEntry(t, archive))))
	if !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("got %v, want the damaged second file to be noticed", err)
	}
	node.expectNoFilesLeft(t)
	node.expectNewestEvent(t, backendinventory.ActionInstall, backendinventory.ResultFailed)
}

func TestUnpackingCanBeCancelled(t *testing.T) {
	node := newEnabledNode(t)
	content := archivetest.Zip(t, archivetest.Entry{Name: "llama-server" + programSuffix(), Content: string(fakeServerProgram(t))}, archivetest.Entry{Name: "zeros", Content: strings.Repeat("0", 4<<20)})
	inspected, stop := make(chan struct{}), make(chan struct{})
	node.manager.measureSpace = func() backendinventory.SpaceMeter {
		calls := 0
		return func(string) (int64, bool, error) {
			if calls++; calls == 2 {
				close(inspected)
				<-stop
			}
			return 1 << 40, true, nil
		}
	}()
	operation, err := node.manager.Install(uploadOf("b1", contentPayload("b1.zip", content)))
	if err != nil {
		t.Fatal(err)
	}
	<-inspected
	if err := operation.Cancel(); err != nil {
		t.Fatal(err)
	}
	close(stop)
	if err := node.finish(t, operation, nil); err == nil {
		t.Fatal("a cancelled installation succeeded")
	}
	node.expectNoFilesLeft(t)
	node.expectNewestEvent(t, backendinventory.ActionInstall, backendinventory.ResultCancelled)
}

type blockedReader struct {
	reading chan struct{}
	closed  chan struct{}
}

func (reader blockedReader) Read([]byte) (int, error) {
	close(reader.reading)
	<-reader.closed
	return 0, errors.New("closed")
}

func (reader blockedReader) Close() error {
	select {
	case <-reader.closed:
	default:
		close(reader.closed)
	}
	return nil
}

func blockedUpload() (InstallRequest, blockedReader) {
	reader := blockedReader{reading: make(chan struct{}), closed: make(chan struct{})}
	return uploadOf("blocked", Payload{FileName: "llama-server", Open: func(context.Context) (io.ReadCloser, error) { return reader, nil }}), reader
}

func TestASecondOperationOfTheSameBackendIsRefused(t *testing.T) {
	node := newEnabledNode(t)
	installed := node.install(t, "b1")
	request, reader := blockedUpload()
	running, err := node.manager.Install(request)
	if err != nil {
		t.Fatal(err)
	}
	<-reader.reading
	conflicts := map[string]error{
		"install":  node.tryInstall(t, uploadOf("b2", contentPayload("llama-server", fakeServerProgram(t)))),
		"activate": node.tryActivate(t, installed),
		"delete":   node.tryDelete(t, installed),
	}
	_, conflicts["disable"] = node.manager.Disable(t.Context())
	for name, err := range conflicts {
		if !errors.Is(err, ErrOperationActive) {
			t.Errorf("%s while an installation runs = %v", name, err)
		}
	}
	other := uploadOf("sd", contentPayload("sd-server", fakeServerProgram(t)))
	other.BackendID = backendkind.SDServer
	if err := node.tryInstall(t, other); err != nil {
		t.Errorf("another backend was blocked: %v", err)
	}
	if err := running.Cancel(); err != nil {
		t.Fatal(err)
	}
	if err := node.finish(t, running, nil); !errors.Is(err, ErrCancelled) {
		t.Fatalf("cancelled operation returned %v", err)
	}
	node.install(t, "after the cancellation")
}

func TestClosingCancelsAndWaits(t *testing.T) {
	node := newEnabledNode(t)
	request, reader := blockedUpload()
	operation, err := node.manager.Install(request)
	if err != nil {
		t.Fatal(err)
	}
	<-reader.reading
	if err := node.manager.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	node.expectNoFilesLeft(t)
	node.expectNewestEvent(t, backendinventory.ActionInstall, backendinventory.ResultCancelled)
	if err := node.finish(t, operation, nil); !errors.Is(err, ErrClosing) {
		t.Fatalf("operation returned %v", err)
	}
	if err := node.tryInstall(t, request); !errors.Is(err, ErrClosing) {
		t.Fatalf("an operation after closing = %v", err)
	}
}
