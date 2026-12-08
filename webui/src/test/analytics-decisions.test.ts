import { describe, expect, it } from "vitest";
import { laneSeries, laneStackedSeries, timelineLaneLabels } from "../domain/lane-series";
import { laneAccent } from "../domain/lanes";
import { analyticsSectionLabel, analyticsSections } from "../features/insights/analytics/analytics-data";
import { recentEventDetail } from "../features/insights/analytics/analytics-event-detail-data";
import type { AnalyticsRecentEvent, AnalyticsTimeline } from "../types";

function decisionBucket(): AnalyticsTimeline {
  return {
    bucket_start: 1,
    request_count: 3,
    input_tokens: 36,
    output_tokens: 0,
    total_tokens: 36,
    image_count: 0,
    embedding_count: 0,
    audio_seconds: 0,
    load_count: 0,
    vram_peak_mb: 0,
    vram_peak_percent: 0,
    vram_total_mb: 0,
    model_vram_estimate_mb: 0,
    sections: [{section: "decision", request_count: 3}]
  };
}

function decisionEvent(): AnalyticsRecentEvent {
  return {
    node_id: "node-a",
    model_id: "clef",
    section: "decision",
    backend_mode: "llama_sdcpp",
    event_type: "request",
    route: "/v1/systemone",
    status_code: 200,
    success: true,
    started_at: 1,
    finished_at: 2,
    duration_ms: 1,
    input_tokens: 12,
    output_tokens: 0
  };
}

describe("decision analytics", () => {
  it("gives decision traffic its own Decisions lane with the decision accent", () => {
    const series = laneSeries([decisionBucket()]);

    expect(series.lanes).toEqual(["decision"]);
    expect(series.values.decision).toEqual([3]);
    expect(timelineLaneLabels.decision).toBe("Decisions");
    expect(laneStackedSeries(series).layers[0]?.accent).toBe("lane-decision");
    expect(laneAccent("decisions")).toBe("lane-decision");
  });

  it("offers the decision section as an analytics filter", () => {
    expect(analyticsSections.map(choice => choice.value)).toContain("decision");
    expect(analyticsSectionLabel("decision")).toBe("Decisions");
  });

  it("describes a decision request by its input tokens only", () => {
    expect(recentEventDetail(decisionEvent(), false)).toBe("12 in");
  });
});
