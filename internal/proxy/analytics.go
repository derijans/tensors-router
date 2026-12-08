package proxy

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	routeranalytics "tensors-router/internal/analytics"
	"tensors-router/internal/hardware"
	"tensors-router/internal/recipes"
)

const analyticsRequestMetadataLimit = 1 << 20

type requestAnalytics struct {
	store        *routeranalytics.Store
	vramEnabled  bool
	vramSource   hardware.VRAMSource
	vramSampler  *hardware.VRAMSampler
	vramInterval time.Duration
	nodeID       string
	loadSection  func(configFilename string, readiness backendReadiness) string
	metrics      *routerMetrics
}

func (analytics *requestAnalytics) newEvent(started time.Time, r *http.Request, body []byte, modelID string, section string, backendMode string) routeranalytics.Event {
	event := routeranalytics.Event{
		NodeID:       analytics.nodeID,
		ModelID:      strings.TrimSpace(modelID),
		Section:      strings.TrimSpace(section),
		BackendMode:  strings.TrimSpace(backendMode),
		Route:        routeranalytics.RouteClass(r.URL.Path),
		StartedAt:    started,
		RequestBytes: int64(len(body)),
	}
	if len(body) <= analyticsRequestMetadataLimit {
		routeranalytics.ApplyRequest(&event, r.URL.Path, body, r.Header.Get(headerContentType))
	}
	return event
}

func (analytics *requestAnalytics) withResponse(response *http.Response, event routeranalytics.Event, finalizers ...routeranalytics.EventFinalizer) *http.Response {
	if response == nil {
		analytics.recordFailure(event, http.StatusBadGateway, finalizers...)
		return response
	}
	response = analytics.metrics.observeResponse(response, event)
	if analytics.store == nil {
		return response
	}
	event.StatusCode = response.StatusCode
	event.Success = response.StatusCode >= 200 && response.StatusCode < 300
	event.AudioLanguage = response.Header.Get("X-Tensors-Audio-Language")
	event.AudioTask = response.Header.Get("X-Tensors-Audio-Task")
	if value, err := strconv.ParseFloat(response.Header.Get("X-Tensors-Audio-Duration"), 64); err == nil {
		event.AudioSeconds = value
	}
	response.Header.Del("X-Tensors-Audio-Language")
	response.Header.Del("X-Tensors-Audio-Task")
	response.Header.Del("X-Tensors-Audio-Duration")
	if response.Body == nil {
		analytics.recordFinished(event, finalizers...)
		return response
	}
	response.Body = routeranalytics.NewResponseObserver(analytics.store, event, response.Header.Get(headerContentType), response.Body, finalizers...)
	return response
}

const statusClientClosedRequest = 499

func (analytics *requestAnalytics) recordForwardFailure(requestContext context.Context, event routeranalytics.Event, err error, finalizers ...routeranalytics.EventFinalizer) {
	if requestContext.Err() != nil {
		event.Aborted = true
		analytics.recordFailure(event, statusClientClosedRequest, finalizers...)
		return
	}
	status, _, _ := backendFailureResponse(err)
	if err != nil {
		event.ErrorMessage = err.Error()
		event.UpstreamStatus = upstreamStatusOf(err)
	}
	analytics.recordFailure(event, status, finalizers...)
}

func (analytics *requestAnalytics) recordFailure(event routeranalytics.Event, statusCode int, finalizers ...routeranalytics.EventFinalizer) {
	analytics.metrics.requestFinished(event, statusCode)
	if analytics.store == nil {
		return
	}
	event.StatusCode = statusCode
	event.Success = false
	analytics.recordFinished(event, finalizers...)
}

func (analytics *requestAnalytics) recordFinished(event routeranalytics.Event, finalizers ...routeranalytics.EventFinalizer) {
	if analytics.store == nil {
		return
	}
	event.FinishedAt = time.Now()
	if event.StartedAt.IsZero() {
		event.StartedAt = event.FinishedAt
	}
	event.DurationMS = event.FinishedAt.Sub(event.StartedAt).Milliseconds()
	for _, finalizer := range finalizers {
		if finalizer != nil {
			finalizer(&event)
		}
	}
	analytics.store.Record(event)
}

func stampLoadedModel(runtime *backendRuntime) routeranalytics.EventFinalizer {
	if runtime == nil || runtime.state == nil {
		return nil
	}
	return func(event *routeranalytics.Event) {
		if event == nil || event.ModelID != "" {
			return
		}
		event.ModelID, event.ConfigFilename = runtime.state.loadedModel()
	}
}

func textAnalyticsSection(path string) string {
	if isDecisionPath(path) {
		return routeranalytics.SectionDecision
	}
	if isEmbeddingsPath(path) {
		return routeranalytics.SectionEmbed
	}
	return routeranalytics.SectionLLM
}

func audioAnalyticsSection(lane string) string {
	if lane == recipes.KindMusic {
		return routeranalytics.SectionMusic
	}
	return routeranalytics.SectionVoice
}
