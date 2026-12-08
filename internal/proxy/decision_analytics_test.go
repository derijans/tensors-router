package proxy

import (
	"net/http"
	"testing"

	routeranalytics "tensors-router/internal/analytics"
)

func TestAnalyticsRecordsDecisionRequestsInTheDecisionSection(t *testing.T) {
	service, _ := newDecisionTestService(t, map[string]string{"clef": decisionOnlyConfig})
	service.analytics.store = newProxyAnalyticsStore(t, "local")

	recorder := postDecisionRequest(service, pathSystemOne, `{"model":"clef","questions":{"q1":{"type":"choice"}}}`, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	response := queryProxyAnalytics(t, service.analytics.store)
	requestEvent := recentEventOfType(t, response, routeranalytics.EventTypeRequest)
	if requestEvent.Section != routeranalytics.SectionDecision || requestEvent.InputTokens != 12 {
		t.Fatalf("decision request analytics %#v, want decision section with 12 input tokens", requestEvent)
	}
	loadEvent := recentEventOfType(t, response, routeranalytics.EventTypeModelLoad)
	if loadEvent.Section != routeranalytics.SectionDecision {
		t.Fatalf("decision-only config load %#v, want the decision section", loadEvent)
	}
}
