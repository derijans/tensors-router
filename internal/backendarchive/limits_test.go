package backendarchive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tensors-router/internal/backendarchive/archivetest"
)

func TestArchivesOverALimitAreRefused(t *testing.T) {
	small := Limits{Entries: 3, UnpackedBytes: 1000, PathLength: 20}
	tests := []struct {
		name    string
		entries []archivetest.Entry
	}{
		{"entries", []archivetest.Entry{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}}},
		{"unpacked bytes of one file", []archivetest.Entry{{Name: "a", Content: strings.Repeat("x", 1001)}}},
		{"unpacked bytes of all files", []archivetest.Entry{{Name: "a", Content: strings.Repeat("x", 600)}, {Name: "b", Content: strings.Repeat("x", 600)}}},
		{"path length", []archivetest.Entry{{Name: "directory/" + strings.Repeat("n", 11)}}},
	}
	for _, builder := range archiveBuilders {
		for _, test := range tests {
			t.Run(string(builder.format)+"/"+test.name, func(t *testing.T) {
				outputDir := t.TempDir()
				err := unpack(t, saveArchive(t, builder.build(t, test.entries...)), builder.format, outputDir, small)
				if !errors.Is(err, ErrLimitExceeded) {
					t.Fatalf("got error %v, want a limit refusal", err)
				}
				assertNothingWritten(t, outputDir)
			})
		}
	}
}

func TestArchivesExactlyAtTheLimitsAreAccepted(t *testing.T) {
	limits := Limits{Entries: 2, UnpackedBytes: 1000, PathLength: 20}
	entries := []archivetest.Entry{{Name: strings.Repeat("n", 20), Content: strings.Repeat("x", 600)}, {Name: "b", Content: strings.Repeat("x", 400)}}
	for _, builder := range archiveBuilders {
		if err := unpack(t, saveArchive(t, builder.build(t, entries...)), builder.format, t.TempDir(), limits); err != nil {
			t.Fatalf("%s: %v", builder.format, err)
		}
	}
}

func TestLinkCopiesCountTowardsTheUnpackedLimit(t *testing.T) {
	entries := []archivetest.Entry{{Name: "lib.so.1", Content: strings.Repeat("x", 400)}, {Name: "lib.so", LinkTarget: "lib.so.1"}, {Name: "lib.so.0", LinkTarget: "lib.so.1"}}
	for _, builder := range archiveBuilders {
		err := unpack(t, saveArchive(t, builder.build(t, entries...)), builder.format, t.TempDir(), Limits{Entries: 3, UnpackedBytes: 1000, PathLength: 20})
		if !errors.Is(err, ErrLimitExceeded) {
			t.Fatalf("%s: got error %v, want a limit refusal", builder.format, err)
		}
	}
}

func TestFalseHeaderSizeCannotWritePastTheLimit(t *testing.T) {
	limits := Limits{Entries: 10, UnpackedBytes: 64 << 10, PathLength: 240}
	archivePath := saveArchive(t, zipDeclaringSize(t, bytes.Repeat([]byte("x"), 8<<20), 10))
	outputDir := t.TempDir()
	if err := unpack(t, archivePath, FormatZip, outputDir, limits); err == nil {
		t.Fatal("an archive that declares 10 bytes and unpacks to 8 MiB was accepted")
	}
	if written := bytesBelow(t, outputDir); written > limits.UnpackedBytes {
		t.Fatalf("wrote %d bytes, the limit is %d", written, limits.UnpackedBytes)
	}
}

func TestMeteredContentStopsAtTheBudgetWhateverTheHeaderSaid(t *testing.T) {
	outputDir := t.TempDir()
	output := openTestRoot(t, outputDir)
	output.budget = newByteBudget(context.Background(), 64<<10)
	err := output.writeFile("server", strings.NewReader(strings.Repeat("x", 8<<20)), 0o755)
	if !errors.Is(err, ErrLimitExceeded) {
		t.Fatalf("got error %v, want a limit refusal", err)
	}
	if written := bytesBelow(t, outputDir); written > 64<<10 {
		t.Fatalf("wrote %d bytes, the limit is %d", written, 64<<10)
	}
}

func TestTarContentHiddenInIgnoredEntriesStillCounts(t *testing.T) {
	hidden := strings.Repeat("x", 4<<20)
	archivePath := saveArchive(t, archivetest.TarGzHeaders(t, archivetest.TarEntry{Header: tar.Header{Name: "hidden", Typeflag: 'Z', Size: int64(len(hidden))}, Content: hidden}))
	_, err := Inspect(context.Background(), archivePath, FormatTarGz, Limits{Entries: 10, UnpackedBytes: 1000, PathLength: 240})
	if !errors.Is(err, ErrLimitExceeded) {
		t.Fatalf("got error %v, want a limit refusal", err)
	}
}

func TestCancelledExtractionStops(t *testing.T) {
	for _, builder := range archiveBuilders {
		archivePath := saveArchive(t, builder.build(t, archivetest.Entry{Name: "server", Content: "server"}))
		archive, err := Inspect(context.Background(), archivePath, builder.format, DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := archive.Extract(ctx, Extraction{Destination: openTestRoot(t, t.TempDir()).root}); !errors.Is(err, context.Canceled) {
			t.Fatalf("%s: got error %v, want cancellation", builder.format, err)
		}
	}
}

func zipDeclaringSize(t *testing.T, content []byte, declaredSize uint64) []byte {
	t.Helper()
	var compressed bytes.Buffer
	compressor, err := flate.NewWriter(&compressed, flate.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compressor.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := compressor.Close(); err != nil {
		t.Fatal(err)
	}
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	entry, err := archive.CreateRaw(&zip.FileHeader{Name: "server", Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(content), CompressedSize64: uint64(compressed.Len()), UncompressedSize64: declaredSize})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write(compressed.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func bytesBelow(t *testing.T, directory string) int64 {
	t.Helper()
	total := int64(0)
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("measure %s: %w", path, err)
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return total
}

func TestUnpackedBytesIncludeTheCopiesOfLinks(t *testing.T) {
	entries := []archivetest.Entry{{Name: "lib.so.1", Content: strings.Repeat("x", 400)}, {Name: "lib.so", LinkTarget: "lib.so.1"}, {Name: "server", Content: "server"}}
	for _, builder := range archiveBuilders {
		archivePath := saveArchive(t, builder.build(t, entries...))
		archive, err := Inspect(context.Background(), archivePath, builder.format, DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		outputDir := t.TempDir()
		if err := unpack(t, archivePath, builder.format, outputDir, DefaultLimits()); err != nil {
			t.Fatal(err)
		}
		if written := bytesBelow(t, outputDir); archive.UnpackedBytes() != written {
			t.Errorf("%s: announced %d bytes, wrote %d", builder.format, archive.UnpackedBytes(), written)
		}
	}
}

func TestExtractionStopsAtTheAvailableBytes(t *testing.T) {
	entries := []archivetest.Entry{{Name: "a", Content: strings.Repeat("x", 600)}, {Name: "b", Content: strings.Repeat("x", 600)}}
	for _, builder := range archiveBuilders {
		archive, err := Inspect(context.Background(), saveArchive(t, builder.build(t, entries...)), builder.format, DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		outputDir := t.TempDir()
		err = archive.Extract(context.Background(), Extraction{Destination: openTestRoot(t, outputDir).root, AvailableBytes: 1000})
		if !errors.Is(err, ErrLimitExceeded) {
			t.Fatalf("%s: got %v, want a refusal", builder.format, err)
		}
		if written := bytesBelow(t, outputDir); written > 1000 {
			t.Fatalf("%s: wrote %d bytes, 1000 were available", builder.format, written)
		}
	}
}
