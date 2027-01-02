package vllmconvert

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"tensors-router/internal/downloader"
	"tensors-router/internal/siteapi"
	"tensors-router/internal/vllm"
	"tensors-router/internal/vllmconversion"
)

func (waiting *waitingConversions) advance(entry *waitingEntry) {
	if waiting.component.options.Downloader == nil {
		waiting.fail(entry, errors.New(waiting.component.downloaderView().Reason))
		return
	}
	if entry.conversion.JobID == "" {
		waiting.begin(entry)
		return
	}
	waiting.followJob(entry)
}

func (waiting *waitingConversions) begin(entry *waitingEntry) {
	conversion, service := entry.conversion, waiting.component.options.Downloader
	snapshot, complete, err := service.CompleteSnapshot(waiting.context, downloader.RepositoryRequest{Repository: conversion.Repository, Revision: conversion.Commit, Token: entry.token})
	if err != nil {
		waiting.fail(entry, err)
		return
	}
	if complete {
		waiting.finish(entry, snapshot.Folder, snapshot.TreeSHA256)
		return
	}
	if waiting.isCancelled(entry) {
		return
	}
	job, err := service.CreateJob(waiting.context, downloader.CreateJobRequest{
		Repository: conversion.Repository, Revision: conversion.Commit, Mode: "snapshot", Token: entry.token, ConfirmUnsafe: conversion.ConfirmUnsafe,
	})
	if err != nil {
		waiting.fail(entry, err)
		return
	}
	waiting.rememberJob(entry, job)
}

func (waiting *waitingConversions) rememberJob(entry *waitingEntry, job downloader.DownloadJob) {
	waiting.mu.Lock()
	entry.conversion.JobID, entry.view.JobID = job.ID, job.ID
	entry.jobUnsaved = true
	cancelled := entry.cancelled
	waiting.mu.Unlock()
	if cancelled {
		_, _ = waiting.component.options.Downloader.Cancel(job.ID)
		return
	}
	waiting.saveJob(entry)
	waiting.show(entry, job)
}

func (waiting *waitingConversions) saveJob(entry *waitingEntry) {
	if !entry.jobUnsaved {
		return
	}
	if err := waiting.folder.save(entry.conversion); err != nil {
		waiting.component.logger.Printf("waiting vLLM conversion %s could not be saved yet: %v", entry.conversion.ID, err)
		return
	}
	entry.jobUnsaved = false
	if waiting.isCancelled(entry) {
		_ = waiting.folder.remove(entry.conversion.ID)
	}
}

func (waiting *waitingConversions) followJob(entry *waitingEntry) {
	waiting.saveJob(entry)
	job, found, err := waiting.component.options.Downloader.Job(entry.conversion.JobID)
	switch {
	case err != nil:
		waiting.component.logger.Printf("download job=%s of a vLLM conversion could not be read: %v", entry.conversion.JobID, err)
	case !found:
		waiting.fail(entry, errors.New("the download is not known any more; cancel this conversion and start it again"))
	case job.State == downloader.JobCancelled:
		if err := waiting.forget(entry); err != nil {
			waiting.component.logger.Printf("cancelled vLLM conversion %s could not be removed: %v", entry.conversion.ID, err)
		}
	case job.State == downloader.JobCompleted:
		folder, err := downloader.SnapshotDirectory(waiting.component.options.Downloader.Capability().StorageRoot, job.Repository, job.Commit)
		if err != nil {
			waiting.fail(entry, err)
			return
		}
		waiting.finish(entry, folder, job.TreeSHA256)
	default:
		waiting.show(entry, job)
	}
}

func (waiting *waitingConversions) show(entry *waitingEntry, job downloader.DownloadJob) {
	states := map[downloader.JobState]string{
		downloader.JobQueued: siteapi.WaitingDownloading, downloader.JobRunning: siteapi.WaitingDownloading,
		downloader.JobPaused: siteapi.WaitingPaused, downloader.JobFailed: siteapi.WaitingFailed,
	}
	waiting.update(entry, func(view *siteapi.VLLMWaitingConversion) {
		view.State, view.CompletedBytes, view.TotalBytes, view.Error = states[job.State], job.CompletedBytes, job.TotalBytes, job.Error
	})
}

func (waiting *waitingConversions) finish(entry *waitingEntry, folder string, digest string) {
	conversion := entry.conversion
	config, err := vllmconversion.WithDownloadedSnapshot(conversion.Config, vllm.SnapshotIdentity{Repository: conversion.Repository, Revision: conversion.Commit, Path: folder, TreeDigest: digest})
	if err != nil {
		waiting.fail(entry, err)
		return
	}
	if !waiting.startsWriting(entry) {
		return
	}
	name, err := waiting.createUnderFreeName(conversion.Name, config)
	if err != nil {
		waiting.fail(entry, fmt.Errorf("the download is complete, but the config could not be written: %w", err))
		return
	}
	if err := waiting.folder.remove(conversion.ID); err != nil {
		waiting.component.logger.Printf("finished vLLM conversion %s could not be removed: %v", conversion.ID, err)
	}
	waiting.mu.Lock()
	defer waiting.mu.Unlock()
	entry.finishedAt, entry.token = time.Now(), ""
	entry.view.Name, entry.view.State, entry.view.Error = name, siteapi.WaitingDone, ""
	entry.view.CompletedBytes = entry.view.TotalBytes
	waiting.component.logger.Printf("vLLM config created from=%q name=%q repository=%q", conversion.Source, name, conversion.Repository)
}

func (waiting *waitingConversions) createUnderFreeName(wanted string, config map[string]json.RawMessage) (string, error) {
	taken, err := waiting.component.deps.TakenNames()
	if err != nil {
		return "", err
	}
	for number := 1; ; number++ {
		name := numberedName(wanted, number)
		if waiting.component.holdsConfig(name, config) {
			return name, nil
		}
		if isTaken(name, taken) {
			continue
		}
		err := waiting.component.createConfig(name, config)
		var problem requestProblem
		if !errors.As(err, &problem) || problem.code != nameTaken {
			return name, err
		}
	}
}

func (waiting *waitingConversions) startsWriting(entry *waitingEntry) bool {
	waiting.mu.Lock()
	defer waiting.mu.Unlock()
	entry.writing = !entry.cancelled
	return entry.writing
}

func (waiting *waitingConversions) isCancelled(entry *waitingEntry) bool {
	waiting.mu.Lock()
	defer waiting.mu.Unlock()
	return entry.cancelled
}
