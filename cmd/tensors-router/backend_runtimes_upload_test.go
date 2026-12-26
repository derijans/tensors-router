package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"tensors-router/internal/config"
	"tensors-router/internal/proxy/backendruntimes"
	"tensors-router/internal/siteapi"
)

func formatID(id int64) string {
	return strconv.FormatInt(id, 10)
}

func sendHead(t *testing.T, address string, path string, contentLength string, headers ...string) net.Conn {
	t.Helper()
	connection, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	head := fmt.Sprintf("PUT %s HTTP/1.1\r\nHost: router\r\n%s\r\n%s\r\n", path, contentLength, strings.Join(append(headers, ""), "\r\n"))
	if _, err := io.WriteString(connection, head); err != nil {
		t.Fatal(err)
	}
	return connection
}

func readAnswer(t *testing.T, connection net.Conn) answer {
	t.Helper()
	if err := connection.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(connection), nil)
	if err != nil {
		t.Fatalf("no answer: %v", err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return answer{status: response.StatusCode, body: content}
}

const (
	adminHeader    = "Authorization: Bearer " + testAdminToken
	uploadPath     = backendruntimes.SitePath + "/llama-server/upload?filename=llama-server"
	announcedBytes = 1 << 20
)

func TestAnUploadIsRefusedBeforeItsBodyArrives(t *testing.T) {
	t.Parallel()
	node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN})
	node.as(t, testAdminToken).enable()
	size := "Content-Length: " + strconv.Itoa(announcedBytes)
	address := node.server.Listener.Addr().String()
	tests := []struct {
		name, path, size string
		headers          []string
		status           int
		errorType        string
	}{
		{"no token", uploadPath, size, nil, http.StatusForbidden, "admin_token_required"},
		{"no size", uploadPath, "Transfer-Encoding: chunked", []string{adminHeader, "Connection: close"}, http.StatusLengthRequired, "upload_size_required"},
		{"too large", uploadPath, "Content-Length: " + strconv.FormatInt(8<<30+1, 10), []string{adminHeader}, http.StatusRequestEntityTooLarge, "upload_too_large"},
		{"no name", strings.Replace(uploadPath, "?filename=llama-server", "", 1), size, []string{adminHeader}, http.StatusBadRequest, "invalid_request_error"},
		{"unusable checksum", uploadPath + "&sha256=abc", size, []string{adminHeader}, http.StatusBadRequest, "invalid_request_error"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			readAnswer(t, sendHead(t, address, test.path, test.size, test.headers...)).expect(t, test.status, test.errorType)
		})
	}
	node.expectNoUploadLeftBehind(t)
}

func TestAnUploadThatDoesNotFinishLeavesNoFiles(t *testing.T) {
	t.Parallel()
	node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN})
	admin := node.as(t, testAdminToken)
	admin.enable()
	address := node.server.Listener.Addr().String()

	connection := sendHead(t, address, uploadPath, "Content-Length: "+strconv.Itoa(announcedBytes), adminHeader)
	if _, err := connection.Write(bytes.Repeat([]byte("x"), announcedBytes/2)); err != nil {
		t.Fatal(err)
	}
	admin.awaitReceived(announcedBytes / 2)
	admin.upload("filename=second", strings.NewReader("data"), 4).expect(t, http.StatusConflict, "backend_operation_active")
	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}
	if operation := admin.finishedOperation(); operation.State != "failed" {
		t.Fatalf("operation = %+v", operation)
	}
	node.expectNoUploadLeftBehind(t)

	cancelled := sendHead(t, address, uploadPath, "Content-Length: "+strconv.Itoa(announcedBytes), adminHeader)
	if _, err := cancelled.Write([]byte("some bytes")); err != nil {
		t.Fatal(err)
	}
	admin.awaitReceived(len("some bytes"))
	decodeAnswer[siteapi.BackendOperationResponse](t, admin.call(http.MethodPost, "/llama-server/operation/cancel", ""), http.StatusAccepted)
	readAnswer(t, cancelled).expect(t, http.StatusConflict, "backend_operation_cancelled")
	node.expectNoUploadLeftBehind(t)

	drained := sendHead(t, address, uploadPath, "Content-Length: "+strconv.Itoa(announcedBytes), adminHeader)
	if _, err := drained.Write([]byte("other data")); err != nil {
		t.Fatal(err)
	}
	admin.awaitReceived(len("other data"))
	node.runtime.router.BeginDrain()
	readAnswer(t, drained).expect(t, http.StatusServiceUnavailable, "router_draining")
	node.expectNoUploadLeftBehind(t)
}

func (caller caller) awaitReceived(bytes int) {
	caller.t.Helper()
	caller.awaitReceivedBetween(bytes, bytes)
}

func (caller caller) awaitReceivedBetween(fewest int, most int) {
	caller.t.Helper()
	ctx, cancel := context.WithTimeout(caller.t.Context(), 20*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		if operation := caller.llama().Operation; operation != nil && operation.State == "running" && operation.ReceivedBytes >= int64(fewest) && operation.ReceivedBytes <= int64(most) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	caller.t.Fatalf("%d bytes did not arrive", fewest)
}

func TestAnUploadIsNeverLongerThanAnnounced(t *testing.T) {
	t.Parallel()
	node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN})
	admin := node.as(t, testAdminToken)
	admin.enable()
	connection := sendHead(t, node.server.Listener.Addr().String(), uploadPath, "Content-Length: 10", adminHeader)
	if _, err := connection.Write(bytes.Repeat([]byte("x"), 1000)); err != nil {
		t.Fatal(err)
	}
	if received := decodeAnswer[siteapi.BackendUploadResponse](t, readAnswer(t, connection), http.StatusAccepted).Operation.ReceivedBytes; received != 10 {
		t.Fatalf("%d bytes were received", received)
	}
	if operation := admin.finishedOperation(); operation.State != "failed" || !strings.Contains(operation.Error, "not a program") {
		t.Fatalf("operation = %+v", operation)
	}
	node.expectNoUploadLeftBehind(t)
}

func TestAnUploadWithAnotherChecksumIsRefused(t *testing.T) {
	t.Parallel()
	slave := startRuntimesSlave(t, runtimesNodeOptions{})
	master := startRuntimesMaster(t, "worker", slave.server.URL)
	admin := master.as(t, testAdminToken).onNode("worker")
	admin.enable()
	refused := admin.upload("filename=llama-server&sha256="+strings.Repeat("0", 64), strings.NewReader("data"), 4)
	refused.expect(t, http.StatusUnprocessableEntity, "backend_file_mismatch")
	slave.expectNoUploadLeftBehind(t)
}

func TestOtherRoutesStillRefuseLargeBodies(t *testing.T) {
	t.Parallel()
	node := startRuntimesNode(t, runtimesNodeOptions{profile: config.SecurityProfileTrustedLAN})
	const tooLarge = 9 << 20
	for _, path := range []string{"/settings", "/llama-server/install", "/llama-server/activate"} {
		request := node.as(t, testAdminToken).request(http.MethodPost, path, io.LimitReader(endlessSpaces{}, tooLarge))
		request.ContentLength = tooLarge
		request.Header.Set("Expect", "100-continue")
		node.as(t, "").send(request).expect(t, http.StatusRequestEntityTooLarge, "request_too_large")
	}
}

type endlessSpaces struct{}

func (endlessSpaces) Read(buffer []byte) (int, error) {
	for index := range buffer {
		buffer[index] = ' '
	}
	return len(buffer), nil
}
