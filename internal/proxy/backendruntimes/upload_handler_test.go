package backendruntimes

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendkind"
	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/backendsettings"
	"tensors-router/internal/config"
	"tensors-router/internal/routerstore"
)

type unreadBody struct {
	io.Reader
	wasRead bool
}

func (body *unreadBody) Read(buffer []byte) (int, error) {
	body.wasRead = true
	return body.Reader.Read(buffer)
}

func componentWithSpace(t *testing.T, measure backendinventory.SpaceMeter) (*Component, string) {
	t.Helper()
	directory := t.TempDir()
	file := config.Defaults()
	file.Backend.ManagementDir = filepath.Join(directory, "backends")
	quiet := log.New(io.Discard, "", 0)
	handle, err := routerstore.Open(t.Context(), routerstore.Config{
		Path:    filepath.Join(directory, "router.sqlite"),
		Modules: []routerstore.Module{backendsettings.SchemaModule{}, backendinventory.SchemaModule{}},
		Logger:  quiet,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = handle.Close() })
	settings, err := backendsettings.Open(t.Context(), backendsettings.NewStore(handle.DB(), handle.Reader()), file)
	if err != nil {
		t.Fatal(err)
	}
	management := backendmanagement.New(backendmanagement.Config{
		Settings: settings, Inventory: backendinventory.NewStore(handle.DB(), handle.Reader()), RouterStart: file, MeasureSpace: measure, Logger: quiet,
	})
	t.Cleanup(func() { _ = management.Close(t.Context()) })
	if _, err := management.Enable(t.Context()); err != nil {
		t.Fatal(err)
	}
	return New(nil, Config{Management: management, Settings: settings}, 1<<30, quiet), file.Backend.ManagementDir
}

func TestAnUploadThatDoesNotFitIsRefusedUnread(t *testing.T) {
	const size = 100 << 20
	component, managementDir := componentWithSpace(t, func(string) (int64, bool, error) { return size, true, nil })
	body := &unreadBody{Reader: strings.NewReader("")}
	request := httptest.NewRequest(http.MethodPut, "/upload?filename=llama-server", body)
	request.ContentLength = size
	answered := httptest.NewRecorder()

	component.upload(answered, request, target{backendID: backendkind.LlamaServer})

	if answered.Code != http.StatusInsufficientStorage || !strings.Contains(answered.Body.String(), `"not_enough_space"`) {
		t.Fatalf("status = %d, body = %s", answered.Code, answered.Body)
	}
	if body.wasRead {
		t.Error("the upload was read although it does not fit")
	}
	if left, err := os.ReadDir(filepath.Join(managementDir, ".staging")); err != nil || len(left) > 0 {
		t.Errorf("left behind: %v, %v", left, err)
	}
}
