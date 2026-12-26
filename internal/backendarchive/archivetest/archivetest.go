package archivetest

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"testing"
)

type Entry struct {
	Name       string
	Content    string
	LinkTarget string
}

func Zip(t testing.TB, entries ...Entry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.Name, Method: zip.Deflate}
		content := entry.Content
		if entry.LinkTarget != "" {
			header.SetMode(os.ModeSymlink | 0o777)
			content = entry.LinkTarget
		}
		writer, err := archive.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(writer, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TarGz(t testing.TB, entries ...Entry) []byte {
	t.Helper()
	headers := make([]TarEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.LinkTarget != "" {
			headers = append(headers, TarEntry{Header: tar.Header{Name: entry.Name, Mode: 0o777, Typeflag: tar.TypeSymlink, Linkname: entry.LinkTarget}})
			continue
		}
		headers = append(headers, TarEntry{Header: tar.Header{Name: entry.Name, Mode: 0o755, Size: int64(len(entry.Content))}, Content: entry.Content})
	}
	return TarGzHeaders(t, headers...)
}

type TarEntry struct {
	Header  tar.Header
	Content string
}

func TarGzHeaders(t testing.TB, entries ...TarEntry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	archive := tar.NewWriter(compressed)
	for _, entry := range entries {
		if err := archive.WriteHeader(&entry.Header); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(archive, entry.Content); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
