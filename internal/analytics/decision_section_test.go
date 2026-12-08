package analytics

import (
	"context"
	"net/url"
	"testing"
	"time"
)

func TestDecisionSectionFilterReturnsDecisionEventsOnly(t *testing.T) {
	now := time.Now()
	query, err := QueryFromValues(url.Values{"period": {PeriodAll}, "section": {SectionDecision}}, now)
	if err != nil {
		t.Fatalf("decision section filter rejected: %v", err)
	}
	store := newTestStore(t, "node-a")
	for _, section := range []string{SectionDecision, SectionLLM} {
		store.Record(Event{ModelID: section + "-model", Section: section, StatusCode: 200, Success: true, StartedAt: now.Add(-time.Second), FinishedAt: now, InputTokens: 12})
	}
	if err := store.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	response, err := store.Query(context.Background(), query)
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Recent) != 1 || response.Recent[0].Section != SectionDecision || response.Recent[0].ModelID != "decision-model" {
		t.Fatalf("decision filter returned %#v", response.Recent)
	}
}
