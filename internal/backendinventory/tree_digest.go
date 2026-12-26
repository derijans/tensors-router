package backendinventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
)

var errUnexpectedEntry = errors.New("a link or a special file is in the place of a file or folder")

type Tree struct {
	SHA256    string
	SizeBytes int64
}

func DigestTree(ctx context.Context, root *os.Root) (Tree, error) {
	combined := sha256.New()
	tree := Tree{}
	err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%w: %s", errUnexpectedEntry, name)
		}
		digest, size, err := digestFileIn(ctx, root, name)
		if err != nil {
			return err
		}
		tree.SizeBytes += size
		_, err = fmt.Fprintf(combined, "%s\t%d\t%s\n", strconv.Quote(name), size, digest)
		return err
	})
	if err != nil {
		return Tree{}, err
	}
	tree.SHA256 = hex.EncodeToString(combined.Sum(nil))
	return tree, nil
}

func digestFileIn(ctx context.Context, root *os.Root, name string) (string, int64, error) {
	file, err := root.Open(name)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	return digestContent(ctx, file)
}

func DigestFile(ctx context.Context, path string) (digest string, size int64, err error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", 0, err
	}
	if !info.Mode().IsRegular() {
		return "", 0, fmt.Errorf("%w: %s", errUnexpectedEntry, path)
	}
	return digestContent(ctx, file)
}

const digestBufferBytes = 1 << 20

func digestContent(ctx context.Context, content io.Reader) (string, int64, error) {
	hash := sha256.New()
	size, err := io.CopyBuffer(hash, ContextReader(ctx, content), make([]byte, digestBufferBytes))
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

type contextReader struct {
	ctx     context.Context
	content io.Reader
}

func ContextReader(ctx context.Context, content io.Reader) io.Reader {
	return contextReader{ctx: ctx, content: content}
}

func (reader contextReader) Read(buffer []byte) (int, error) {
	if err := context.Cause(reader.ctx); err != nil {
		return 0, err
	}
	return reader.content.Read(buffer)
}
