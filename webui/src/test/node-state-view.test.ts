import { describe, expect, it } from "vitest";
import { renderNodeStateSnapshot as renderNodeStateSnapshotMarkup } from "../features/nodes/node-state-view";
import { SafeHTML } from "../lib/safe-html";
import type { BackendLifecycleState, NodeState, NodeStateBackend } from "../types";

function snapshot(): NodeState {
  return {
    node_id: "node-a",
    backends: [
      {
        id: "sd-server",
        display_name: "stable-diffusion.cpp",
        mode: "llama_sdcpp",
        lifecycle_state: "ready",
        loaded_models: []
      },
      {
        id: "koboldcpp",
        display_name: "Kobold <unsafe>",
        mode: "kobold",
        lifecycle_state: "ready",
        loaded_models: [
          {model_id: "model <one>", lane: "text", runtime_id: "kobold-text", generation: 7},
          {model_id: "model two", lane: "embeddings", runtime_id: "kobold-embeddings", generation: 8}
        ]
      }
    ],
    active_requests: ["model <one>", "model <one>"]
  };
}

const renderNodeStateSnapshot = (...args: Parameters<typeof renderNodeStateSnapshotMarkup>): string => SafeHTML.render(renderNodeStateSnapshotMarkup(...args));

describe("managed backend version", () => {
  it("shows the version and a link to the Backends tab only for backends the router manages", () => {
    const html = renderNodeStateSnapshot("node-a", snapshot(), "", "", {"sd-server": "master-1288"});

    expect(html).toContain("Version: master-1288");
    expect(html.match(/data-node-backend-runtimes="node-a"/g)).toHaveLength(1);
  });
});

describe("node state view", () => {
  it("renders escaped values, fixed backend order, and duplicate active model names", () => {
    const html = renderNodeStateSnapshot("node-a", snapshot(), "");

    expect(html).toContain("Kobold &lt;unsafe&gt;");
    expect(html).toContain("model &lt;one&gt;");
    expect(html).not.toContain("model <one>");
    expect(html.indexOf("Kobold &lt;unsafe&gt;")).toBeLessThan(html.indexOf("stable-diffusion.cpp"));
    expect(html.match(/<li>model &lt;one&gt;<\/li>/g)).toHaveLength(2);
  });

  it("lists held and lent requests with their helper, escaped", () => {
    const state = snapshot();
    state.held_requests = [
      {lane: "image", model_id: "krea <a>", state: "held", waiting_ms: 12400},
      {lane: "text", model_id: "gemma", state: "lent", waiting_ms: 3000, helper_node_id: "master", helper_model_id: "gemma <b>"}
    ];

    const html = renderNodeStateSnapshot("node-a", state, "");

    expect(html).toContain("Held requests");
    expect(html).toContain("krea &lt;a&gt;");
    expect(html).toContain("12.4s");
    expect(html).toContain("→ master/gemma &lt;b&gt;");
    expect(html.match(/class="node-held-request"/g)).toHaveLength(2);
  });

  it("tells a request held for a faster helper apart from one only queued for the backend", () => {
    const state = snapshot();
    state.held_requests = [
      {lane: "image", model_id: "krea", state: "held", waiting_ms: 1000},
      {lane: "image", model_id: "krea", state: "queued", waiting_ms: 500}
    ];

    const html = renderNodeStateSnapshot("node-a", state, "");

    expect(html).toMatch(/badge[^>]*tone-warning[^>]*>held</);
    expect(html).toMatch(/badge[^>]*tone-neutral[^>]*>queued</);
  });

  it("says so when the router holds nothing back", () => {
    const html = renderNodeStateSnapshot("node-a", {...snapshot(), held_requests: []}, "");

    expect(html).toContain("No held requests.");
  });

  it("renders a node that reports its request lists as null", () => {
    const html = renderNodeStateSnapshot("node-a", {...snapshot(), active_requests: null, held_requests: null}, "");

    expect(html).toContain("No active requests.");
    expect(html).not.toContain("Held requests");
  });

  it("omits the held section for a node that does not report it", () => {
    const html = renderNodeStateSnapshot("node-a", snapshot(), "");

    expect(html).not.toContain("Held requests");
  });

  it("renders explicit empty states", () => {
    const html = renderNodeStateSnapshot("empty", {node_id: "empty", backends: [], active_requests: []}, "");

    expect(html).toContain("No backend binaries detected.");
    expect(html).toContain("No active requests.");
  });

  it("disables only the pending runtime row", () => {
    const html = renderNodeStateSnapshot("node-a", snapshot(), "koboldcpp kobold-text");
    const buttons = html.match(/<button[^>]*>/g) || [];

    expect(buttons).toHaveLength(2);
    expect(buttons[0]).toContain("disabled");
    expect(buttons[1]).not.toContain("disabled");
    expect(buttons[0]).toContain('data-generation="7"');
    expect(buttons[0]).toContain('data-node-id="node-a"');
  });

  it("offers the install for needs-init and retryable failures, without the profile that failed", () => {
    const needsInitialization = renderVLLMBackend("needs_init");
    const retryableFailure = renderVLLMBackend("failed", {error: "import <failed>", retryable: true, selected_profile: "broken-profile"});
    const terminalFailure = renderVLLMBackend("failed", {error: "unsupported build", retryable: false});

    expect(needsInitialization).toMatch(/<button[^>]*data-vllm-install="node-a"[^>]*>Install vLLM<\/button>/);
    expect(retryableFailure).toContain(">Install vLLM</button>");
    expect(retryableFailure).toContain("import &lt;failed&gt;");
    expect(retryableFailure).not.toMatch(/<button[^>]*broken-profile/);
    expect(terminalFailure).not.toContain("data-vllm-install");
  });

  it("renders initialization progress, offers no second start, and permits cancellation", () => {
    const html = renderVLLMBackend("initializing", {
      selected_profile: "cuda",
      detected_profile: "nvidia-h100",
      initialization_phase: "smoke <test>",
      initialization_bytes: 1024,
      initialization_total_bytes: 2048
    });

    expect(html).toContain("smoke &lt;test&gt;");
    expect(html).toContain('value="1024" max="2048"');
    expect(html).toContain("1.0 KB / 2.0 KB (50%)");
    expect(html).not.toContain("data-vllm-install");
    expect(html).toContain("data-node-backend-init-cancel");
  });

  it("keeps loaded models reachable while another installation is being prepared", () => {
    const html = renderVLLMBackend("initializing", {loaded_models: [{model_id: "qwen", lane: "text", runtime_id: "vllm-text", generation: 3}]});

    expect(html).toMatch(/data-node-unload[^>]*data-runtime-id="vllm-text"/);
  });

  it("disables initialization and cancellation controls while each action is pending", () => {
    const needsInitialization: NodeState = {
      node_id: "node-a",
      backends: [{id: "vllm", display_name: "vLLM", mode: "vllm", lifecycle_state: "needs_init", loaded_models: []}],
      active_requests: []
    };
    const initializing: NodeState = {
      node_id: "node-a",
      backends: [{id: "vllm", display_name: "vLLM", mode: "vllm", lifecycle_state: "initializing", loaded_models: []}],
      active_requests: []
    };

    const pendingStart = renderNodeStateSnapshot("node-a", needsInitialization, "", "init vllm");
    const pendingCancel = renderNodeStateSnapshot("node-a", initializing, "", "cancel vllm");

    expect(pendingStart).not.toContain("data-vllm-install");
    expect(pendingCancel).toContain('data-node-backend-init-cancel data-node-id="node-a" data-backend-id="vllm" disabled>Cancelling...</button>');
  });

  it("renders ready identity and suppresses init for unsupported or missing companions", () => {
    const ready = renderVLLMBackend("ready", {runtime_version: "0.10.2", selected_profile: "rocm"});
    const unsupported = renderVLLMBackend("unsupported", {error: "Requires Linux <host>"});
    const missing = renderVLLMBackend("companion_missing");

    expect(ready).toContain("Version: 0.10.2");
    expect(ready).toContain("Profile: rocm");
    expect(ready).toContain("No loaded models.");
    expect(unsupported).toContain("Requires Linux &lt;host&gt;");
    expect(unsupported).not.toContain("data-vllm-install");
    expect(missing).toContain("vLLM companion is missing.");
    expect(missing).not.toContain("data-vllm-install");
  });

  it("offers the three offline launch options for vLLM and reflects the stored selection", () => {
    const html = renderVLLMBackend("ready", {
      launch_options: {hf_hub_offline: true, transformers_offline: false, hf_datasets_offline: true}
    });

    expect(html).toContain("Launch environment");
    expect(html).toContain("HF_HUB_OFFLINE");
    expect(html).toContain("TRANSFORMERS_OFFLINE");
    expect(html).toContain("HF_DATASETS_OFFLINE");
    expect(html).toContain("data-node-backend-launch-apply");
    expect(html).toContain('data-node-backend-launch-option="hf_hub_offline" data-node-id="node-a" data-backend-id="vllm" checked');
    expect(html).toContain('data-node-backend-launch-option="transformers_offline" data-node-id="node-a" data-backend-id="vllm">');
  });

  it("omits launch options for non-vLLM backends and when none are reported", () => {
    const withoutOptions = renderVLLMBackend("ready", {});
    const kobold = renderNodeStateSnapshot("node-a", snapshot(), "");

    expect(withoutOptions).not.toContain("Launch environment");
    expect(kobold).not.toContain("Launch environment");
  });

  it("calls out an unverified manifest distinctly from pinned trust tiers", () => {
    const tuf = renderVLLMBackend("ready", {runtime_version: "0.10.2", manifest_trust: "tuf"});
    const pinned = renderVLLMBackend("ready", {runtime_version: "0.10.2", manifest_trust: "operator-pinned"});
    const unverified = renderVLLMBackend("ready", {runtime_version: "0.10.2", manifest_trust: "unverified"});

    expect(tuf).not.toContain("Manifest trust:");
    expect(tuf).not.toContain("error-text");
    expect(pinned).toContain("Manifest trust: operator-pinned");
    expect(pinned).not.toContain("error-text");
    expect(unverified).not.toContain("Manifest trust:");
    expect(unverified).toContain("error-text");
    expect(unverified).toContain("Unverified install");
  });

  it("shows the resolved ffmpeg path when the node reports one", () => {
    const html = renderNodeStateSnapshot("node-a", {
      ...snapshot(),
      ffmpeg_available: true,
      ffmpeg_path: "/usr/bin/ffmpeg"
    }, "");

    expect(html).toContain("<code>/usr/bin/ffmpeg</code>");
  });

  it("warns which features break when the node reports no ffmpeg", () => {
    const html = renderNodeStateSnapshot("node-a", {...snapshot(), ffmpeg_available: false}, "");

    expect(html).toContain("Not available.");
    expect(html).toContain("Video generation");
  });

  it("says nothing when the node does not report ffmpeg at all", () => {
    const html = renderNodeStateSnapshot("node-a", snapshot(), "");

    expect(html).not.toContain("ffmpeg");
  });

  it("escapes an ffmpeg path so a hostile value cannot inject markup", () => {
    const html = renderNodeStateSnapshot("node-a", {
      ...snapshot(),
      ffmpeg_available: true,
      ffmpeg_path: "/opt/<img src=x onerror=alert(1)>/ffmpeg"
    }, "");

    expect(html).not.toContain("<img src=x");
    expect(html).toContain("&lt;img src=x");
  });
});

function renderVLLMBackend(lifecycleState: BackendLifecycleState, values: Partial<NodeStateBackend> = {}): string {
  return renderNodeStateSnapshot("node-a", {
    node_id: "node-a",
    backends: [{
      id: "vllm",
      display_name: "vLLM",
      mode: "vllm",
      lifecycle_state: lifecycleState,
      loaded_models: [],
      ...values
    }],
    active_requests: []
  }, "");
}

describe("node state view requests", () => {
  it("lists requests of every model with their states instead of the legacy sections", () => {
    const state = snapshot();
    state.requests = [
      {lane: "text", model_id: "model <one>", state: "running", age_ms: 3000},
      {lane: "text", model_id: "waiting <two>", state: "waiting_for_runtime", age_ms: 12400},
      {lane: "text", model_id: "gemma", state: "lent", age_ms: 1000, helper_node_id: "master", helper_model_id: "gemma <b>"}
    ];

    const html = renderNodeStateSnapshot("node-a", state, "");

    expect(html).toContain("waiting &lt;two&gt;");
    expect(html).toContain("waiting for runtime");
    expect(html).toContain("12.4s");
    expect(html).toContain("→ master/gemma &lt;b&gt;");
    expect(html).not.toContain("Active requests");
    expect(html.match(/class="node-request"/g)).toHaveLength(3);
  });

  it("keeps requests of one model apart, each with its own time, oldest first", () => {
    const state = snapshot();
    state.requests = [
      {lane: "text", model_id: "qwen", state: "running", age_ms: 1000},
      {lane: "text", model_id: "qwen", state: "queued", age_ms: 7500},
      {lane: "text", model_id: "qwen", state: "running", age_ms: 4000}
    ];

    const html = renderNodeStateSnapshot("node-a", state, "");

    expect(html.match(/class="node-request"/g)).toHaveLength(3);
    expect(html.indexOf("7.5s")).toBeLessThan(html.indexOf("4.0s"));
    expect(html.indexOf("4.0s")).toBeLessThan(html.indexOf("1.0s"));
  });

  it("falls back to the legacy sections for a node that does not report requests", () => {
    const html = renderNodeStateSnapshot("node-a", snapshot(), "");

    expect(html).toContain("Active requests");
    expect(html).not.toContain('class="node-request"');
  });
});
