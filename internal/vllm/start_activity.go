package vllm

import (
	"bytes"
	"hash/maphash"
	"regexp"
	"sync"
	"time"
)

const (
	maximumRememberedLines = 4096
	maximumUnfinishedLine  = 16 << 10
)

var clockTimePattern = regexp.MustCompile(`\d{2,4}-\d{2}(-\d{2})?[ T]\d{2}:\d{2}:\d{2}([.,]\d+)?`)

type startActivity struct {
	mu         sync.Mutex
	seed       maphash.Seed
	seenLines  map[uint64]struct{}
	unfinished []byte
	lastNews   time.Time
}

func newStartActivity() *startActivity {
	return &startActivity{seed: maphash.MakeSeed(), seenLines: map[uint64]struct{}{}, lastNews: time.Now()}
}

func (activity *startActivity) Write(content []byte) (int, error) {
	activity.mu.Lock()
	defer activity.mu.Unlock()
	if activity.seenLines == nil {
		return len(content), nil
	}
	remaining := append(activity.unfinished, content...)
	for {
		end := bytes.IndexAny(remaining, "\r\n")
		if end < 0 {
			break
		}
		activity.noticeLineLocked(remaining[:end])
		remaining = remaining[end+1:]
	}
	if len(remaining) > maximumUnfinishedLine {
		activity.noticeLineLocked(remaining)
		remaining = nil
	}
	activity.unfinished = append([]byte{}, remaining...)
	return len(content), nil
}

func (activity *startActivity) noticeLineLocked(line []byte) {
	line = bytes.TrimSpace(clockTimePattern.ReplaceAll(line, nil))
	if len(line) == 0 {
		return
	}
	fingerprint := maphash.Bytes(activity.seed, line)
	if _, repeated := activity.seenLines[fingerprint]; repeated {
		return
	}
	if len(activity.seenLines) >= maximumRememberedLines {
		clear(activity.seenLines)
	}
	activity.seenLines[fingerprint] = struct{}{}
	activity.lastNews = time.Now()
}

func (activity *startActivity) quietFor() time.Duration {
	activity.mu.Lock()
	defer activity.mu.Unlock()
	return time.Since(activity.lastNews)
}

func (activity *startActivity) stopWatching() {
	activity.mu.Lock()
	defer activity.mu.Unlock()
	activity.seenLines = nil
	activity.unfinished = nil
}
