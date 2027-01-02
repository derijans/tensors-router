package vllmconvert

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"tensors-router/internal/siteapi"
)

const (
	finishedConversionShownFor = time.Hour
	waitingFolderName          = ".waiting"
)

type waitingConversions struct {
	component *Component
	folder    waitingFolder
	context   context.Context
	stop      context.CancelFunc

	mu       sync.Mutex
	entries  map[string]*waitingEntry
	watching bool
	closed   bool
	watchers sync.WaitGroup
}

type waitingEntry struct {
	conversion  waitingConversion
	view        siteapi.VLLMWaitingConversion
	token       string
	jobUnsaved  bool
	nextAttempt time.Time
	finishedAt  time.Time
	cancelled   bool
	writing     bool
}

func newWaitingConversions(component *Component) *waitingConversions {
	ctx, stop := context.WithCancel(context.Background())
	return &waitingConversions{
		component: component, context: ctx, stop: stop, entries: map[string]*waitingEntry{},
		folder: waitingFolder{path: filepath.Join(component.options.DataDir, "model-files", waitingFolderName)},
	}
}

func (waiting *waitingConversions) start(assessed *assessment, name string) (siteapi.VLLMWaitingConversion, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return siteapi.VLLMWaitingConversion{}, err
	}
	conversion := waitingConversion{
		ID: hex.EncodeToString(random), Name: name, Source: assessed.config.ID,
		Repository: assessed.download.Repository, Commit: assessed.download.Commit, TotalBytes: assessed.download.TotalBytes,
		ConfirmUnsafe: assessed.request.ConfirmUnsafe, Config: assessed.result.Config, CreatedAt: time.Now().UTC(),
	}
	if err := waiting.folder.save(conversion); err != nil {
		return siteapi.VLLMWaitingConversion{}, err
	}
	return waiting.add(conversion, assessed.request.Token), nil
}

func (waiting *waitingConversions) resume() error {
	conversions, err := waiting.folder.load()
	for _, conversion := range conversions {
		waiting.add(conversion, "")
	}
	return err
}

func (waiting *waitingConversions) add(conversion waitingConversion, token string) siteapi.VLLMWaitingConversion {
	waiting.mu.Lock()
	defer waiting.mu.Unlock()
	entry := &waitingEntry{conversion: conversion, token: token, view: siteapi.VLLMWaitingConversion{
		ID: conversion.ID, NodeID: waiting.component.deps.NodeID(), Name: conversion.Name, Source: conversion.Source,
		Repository: conversion.Repository, Commit: conversion.Commit, JobID: conversion.JobID,
		State: siteapi.WaitingStarting, TotalBytes: conversion.TotalBytes,
	}}
	waiting.entries[conversion.ID] = entry
	waiting.watchLocked()
	return entry.view
}

func (waiting *waitingConversions) watchLocked() {
	if waiting.watching || waiting.closed {
		return
	}
	waiting.watching = true
	waiting.watchers.Add(1)
	go waiting.watch()
}

func (waiting *waitingConversions) watch() {
	defer waiting.watchers.Done()
	ticker := time.NewTicker(waiting.component.options.PollInterval)
	defer ticker.Stop()
	for {
		for _, entry := range waiting.due() {
			waiting.advance(entry)
		}
		if waiting.stopWatchingWhenDone() {
			return
		}
		select {
		case <-waiting.context.Done():
			return
		case <-ticker.C:
		}
	}
}

func (waiting *waitingConversions) due() []*waitingEntry {
	waiting.mu.Lock()
	defer waiting.mu.Unlock()
	entries := make([]*waitingEntry, 0, len(waiting.entries))
	for _, entry := range waiting.entries {
		if entry.finishedAt.IsZero() && time.Now().After(entry.nextAttempt) {
			entries = append(entries, entry)
		}
	}
	slices.SortFunc(entries, func(left, right *waitingEntry) int {
		return left.conversion.CreatedAt.Compare(right.conversion.CreatedAt)
	})
	return entries
}

func (waiting *waitingConversions) stopWatchingWhenDone() bool {
	waiting.mu.Lock()
	defer waiting.mu.Unlock()
	for _, entry := range waiting.entries {
		if entry.finishedAt.IsZero() {
			return false
		}
	}
	waiting.watching = false
	return true
}

func (waiting *waitingConversions) update(entry *waitingEntry, change func(*siteapi.VLLMWaitingConversion)) {
	waiting.mu.Lock()
	defer waiting.mu.Unlock()
	change(&entry.view)
}

func (waiting *waitingConversions) fail(entry *waitingEntry, err error) {
	waiting.mu.Lock()
	defer waiting.mu.Unlock()
	if entry.view.Error != err.Error() {
		waiting.component.logger.Printf("vLLM conversion %s name=%q cannot continue: %v", entry.conversion.ID, entry.conversion.Name, err)
	}
	entry.writing = false
	entry.nextAttempt = time.Now().Add(waiting.component.options.RetryInterval)
	entry.view.State, entry.view.Error = siteapi.WaitingFailed, err.Error()
}

func (waiting *waitingConversions) names() []string {
	waiting.mu.Lock()
	defer waiting.mu.Unlock()
	names := make([]string, 0, len(waiting.entries))
	for _, entry := range waiting.entries {
		if entry.finishedAt.IsZero() {
			names = append(names, entry.view.Name)
		}
	}
	return names
}

func (waiting *waitingConversions) views() []siteapi.VLLMWaitingConversion {
	waiting.mu.Lock()
	defer waiting.mu.Unlock()
	views := make([]siteapi.VLLMWaitingConversion, 0, len(waiting.entries))
	for id, entry := range waiting.entries {
		if !entry.finishedAt.IsZero() && time.Since(entry.finishedAt) > finishedConversionShownFor {
			delete(waiting.entries, id)
			continue
		}
		views = append(views, entry.view)
	}
	slices.SortFunc(views, func(left, right siteapi.VLLMWaitingConversion) int { return strings.Compare(left.Name, right.Name) })
	return views
}

func (waiting *waitingConversions) cancel(id string) error {
	waiting.mu.Lock()
	entry := waiting.entries[id]
	if entry == nil || !entry.finishedAt.IsZero() {
		waiting.mu.Unlock()
		return requestProblem{status: 404, code: "conversion_not_found", message: "this conversion is not waiting any more"}
	}
	if entry.writing {
		waiting.mu.Unlock()
		return conflict("conversion_finishing", "the download is complete and the config is being written")
	}
	entry.cancelled = true
	jobID := entry.conversion.JobID
	waiting.mu.Unlock()
	if jobID != "" && waiting.component.options.Downloader != nil {
		if _, err := waiting.component.options.Downloader.Cancel(jobID); err != nil {
			waiting.component.logger.Printf("download job=%s of a cancelled vLLM conversion could not be cancelled: %v", jobID, err)
		}
	}
	return waiting.forget(entry)
}

func (waiting *waitingConversions) forget(entry *waitingEntry) error {
	err := waiting.folder.remove(entry.conversion.ID)
	waiting.mu.Lock()
	defer waiting.mu.Unlock()
	delete(waiting.entries, entry.conversion.ID)
	return err
}

func (waiting *waitingConversions) close(ctx context.Context) error {
	waiting.mu.Lock()
	waiting.closed = true
	waiting.mu.Unlock()
	waiting.stop()
	finished := make(chan struct{})
	go func() {
		waiting.watchers.Wait()
		close(finished)
	}()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return errors.New("waiting vLLM conversions did not stop in time")
	}
}

func (component *Component) listWaiting(context.Context, siteapi.VLLMConversionRequest) (any, error) {
	return siteapi.VLLMWaitingConversions{Conversions: component.waiting.views()}, nil
}

func (component *Component) cancelWaiting(_ context.Context, request siteapi.VLLMConversionRequest) (any, error) {
	if request.WaitingID == "" {
		return nil, invalid("waiting_id is required")
	}
	if err := component.waiting.cancel(request.WaitingID); err != nil {
		return nil, err
	}
	return siteapi.VLLMWaitingConversions{Conversions: component.waiting.views()}, nil
}
