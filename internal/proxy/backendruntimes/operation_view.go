package backendruntimes

import (
	"tensors-router/internal/backendinventory"
	"tensors-router/internal/backendmanagement"
	"tensors-router/internal/siteapi"
)

func operationView(progress backendmanagement.Progress) siteapi.BackendOperation {
	view := siteapi.BackendOperation{
		ID: progress.OperationID, BackendID: progress.BackendID, InstallationID: progress.InstallationID,
		Action: string(progress.Action), State: string(progress.Result()), Step: string(progress.Step),
		ReceivedBytes: progress.ReceivedBytes, ExpectedBytes: progress.ExpectedBytes, Files: filesView(progress.ReceivedFiles),
		Cancellable: progress.Cancellable, Note: progress.Note, StartedAt: knownTime(progress.StartedAt), FinishedAt: knownTime(progress.FinishedAt),
	}
	if progress.Err != nil {
		view.Error = progress.Err.Error()
	}
	return view
}

func eventsView(events []backendinventory.Event, limit int) siteapi.BackendEventsResponse {
	view := siteapi.BackendEventsResponse{Events: make([]siteapi.BackendEvent, len(events))}
	for index, event := range events {
		view.Events[index] = siteapi.BackendEvent{
			ID: event.ID, InstallationID: event.InstallationID, Action: string(event.Action), Result: string(event.Result),
			Detail: event.Detail, StartedAt: knownTime(event.StartedAt), FinishedAt: knownTime(event.FinishedAt),
		}
	}
	if len(events) == limit {
		view.NextBeforeID = events[len(events)-1].ID
	}
	return view
}
