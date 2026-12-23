# Cluster Routing

## Roles

- `standalone` keeps routing and inference on one node.
- `master` combines local and remote model records and accepts client requests.
- `slave` advertises local models and accepts authenticated worker requests from the master.

Use a unique `cluster.node_id` for every node and the same non-placeholder `cluster.token` across the cluster.

A slave requires `cluster.master_url` and its own reachable `cluster.public_url`. A master accepts registration only from URLs listed in `cluster.slave_urls`. Masters also poll configured slave URLs during startup and health intervals.

By default each router serves cluster peers on `server.bind`, the same port as API clients. Set `cluster.bind` to give peers a separate listener with mutual TLS, and point `cluster.public_url`, `cluster.master_url` and `cluster.slave_urls` at that port. See [API certificate and cluster port](Tokens-and-Certificates.md#api-certificate-and-cluster-port).

## Registration and health

Slaves register their snapshots with the master at startup and on the synchronization interval. The master polls configured slaves and marks a node unhealthy when a poll or its authorization fails. Every model on an unhealthy node is unavailable until the next successful poll.

On the local node, text, embedding, multimodal, speech, and music routes use text-side readiness. Image and video routes use image-side readiness. Split transcription uses Whisper `/health`; Kobold capability checks cover its shared process. A local model is selected only when its required lane is available. Remote nodes are tracked by whole-node health, not per lane.

`POST /sdapi/v1/interrupt` on a master also reaches every node that holds an image model, over the cluster-token route `POST /router/v1/node/image/interrupt`. A node that does not answer, or an older node without that route, is logged and does not change the `{}` answer.

Selector-less STT scheduling uses authenticated runtime status from current nodes. It prefers a loaded local STT configuration, then a loaded healthy remote configuration with the shortest whole-node active-plus-queued workload, then a wholly idle capable node. If every node is busy, the master queues locally when compatible, otherwise it chooses the shortest remote whole-node queue. Equal candidates rotate round-robin, and the selected route is reserved before its configuration can load. Nodes without runtime-status support remain available for explicit-model requests but do not participate in automatic selection.

## Backlog lending

Routing links let an operator declare that one model may lend queued work to a
model on another node. A link is one-way: the **owner** lends, the **helper**
borrows. The reverse direction is a separate link and is never implied. Links are
chosen by hand in the WebUI and the two models are not required to share a name, a
config hash, or a checkpoint. The common case is one checkpoint that two nodes
configured differently.

A model that is only a helper never lends. Its own requests are never withdrawn or
reported to the master, and a lease that names it as owner is refused and logged as
`lease_refused` / `not_an_owner`. Its own requests still run through the router
queue, so that its own work always goes ahead of borrowed work.

Image models and LLM models are linked separately, under
`/router/v1/site/routing-groups` and `/router/v1/site/text-routing-groups`. Both
lanes use the same lending rules below. Each lane keeps its own cost model.

### A request goes to the model it names

Links never change where a request is routed. A request for `cc11-ff` is served by
the node or nodes that hold `cc11-ff`, and replicas with the same public ID keep
their usual rotation. A faster linked model on another node does not attract the
request. To spread one ID across nodes, give the configs the same name instead.

### What is lent

A model that is an owner or a helper in any link is enrolled, and its requests are
queued inside the router instead of being handed straight to the backend. Only
`cluster.scheduling_backend_depth` requests reach the backend at once.

This is the intended flow, with the default depth of 2. An owner receives 10
requests for model A:

1. 2 go straight to A's backend: one generating, one waiting inside the backend,
   so A never idles between jobs.
2. The other 8 are held in the router and judged for lending at once.
3. A helper that pays off gets 2 of them in flight when its predicted time per job
   is at most the owner's, otherwise 1.
4. The rest stay held. A is always topped back up to 2 from the held requests.
5. Every result that comes back, from A or from the helper, triggers the next
   decision: top A off, or give the helper more.

Only held requests can be lent. The two in A's pipe never move.

The node that first received the requests owns them and keeps the client
connections for their whole life. It lends surplus backlog; it never transfers
custody.

### Who decides

The master decides; the owner executes. The master pushes the current links to
every slave. An owner reports every queue event of a linked model to the master
(`POST /router/v1/node/offload/event`): each new held request and each finished
job, its own or a lent one. Events for the same model are coalesced, so a burst
costs at most one decision in flight and one queued behind it.

On every event, and on a `cluster.scheduling_refresh_interval` tick as a fallback,
the master polls every node for its queue, whether it accepts borrowed work, how
long it has been idle, and the cost coefficients that node fitted from its own
analytics. For each owner with held work it considers only the helpers that owner
links to, and answers with a lease naming the helper and how many requests that
helper may hold at once, or with no lease. The owner lends held requests up to
the lease's slot count and stops when the answer is no lease. A request already
lent is never recalled. The master rewrites each lent request to the helper's own
model ID.

A lease carries its lifetime (`ttl_ms`), and the owner times it on its own clock,
so clock skew between master and owner does not end a lease early. When the helper
is the master itself, the master serves the lent request in-process and needs no
`cluster.public_url` for it. When the master is the owner, it sends the request
straight to the helper and needs no `cluster.master_url`. The master writes a
`relay_refused` row for every lent request it cannot pass on: `no_live_lease`,
`helper_unreachable` or `forward_failed`. The owner then runs the request itself.

### Pricing

The master compares what the owner needs to drain its backlog alone against what
the helper needs to hand back the first lent job, model load included. A load is
paid once and amortises over every job that then flows through the slot, which is
why a deep backlog justifies a switch that a shallow one does not.

A model has its own cost fit once it has `cluster.scheduling_min_samples` measured
requests inside `cluster.scheduling_sample_window`. When the requests vary in size,
the fit scales with the work. When every request did the same work (for example
image jobs that all use one size and step count), the model is priced at its mean
duration for that work only, and a request of a different size stays unpriced. A helper with
no fit of its own is priced with the owner's fit for the same work, and switches
to its own as soon as it has one. Every successful load counts as load-cost data,
including loads that were never followed by a generation, so a helper that was
only ever loaded still has a switch cost.

A helper also counts as loaded when its runtime holds a compatible [Jinja kwargs profile](Model-Configs-and-Routing#jinja-kwargs-profiles) of the linked model. The runtime serves both without a reload, so the lease has no switch or restore cost and recent traffic on the helper does not hold it back. A profile that runs in its [own process](Backends#separate-runtimes) is not covered by this. A helper on an older router version does not report its compatible profiles, so there only the exact config counts.

A helper whose model is not loaded has to push out whatever it holds. The price of a lease then includes loading that displaced model again, so a helper is not displaced when getting its own model back costs more than the owner saves. If the displaced model has no measured load time, the helper is skipped (`restore_unpriced`). A helper that served its own request more recently than the switch and the way back would take is skipped too (`helper_recently_busy`), because its own traffic is likely to return before the lent work pays for the detour.

A helper whose model runs on a different backend family than the one the node is running (for example a KoboldCpp model on a node serving llama.cpp) stops that whole family to take the work, so its transcription model counts as displaced as well. Such a helper is lent to only when the cost rule pays and is never probed; while either side is unpriced it is skipped with `family_switch_unpriced`.

### Probes

A helper that the cost rule does not choose still gets a one-request probe once
it has been idle for `cluster.offload_probe_idle` (default `5s`). A helper that would have to switch models waits twelve times as long, since a probe has no price to weigh against its own traffic. This applies as long as it is
accepting borrowed work, its link allows it to take the work, and, for text, its
context window holds the work. Probes happen even when the owner is faster or
neither side is priced yet, so every linked pair gradually gathers the samples its
own fit needs. Idle here means idle from the helper's own work: its own requests
and any model load it does for itself (including a restore after borrowing) count
as busy, while borrowed work does not, so a helper that just finished a lent job is
probed again without waiting out the idle time a second time. When a probe is held back only because the helper has not idled
long enough yet, the master decides again the moment it has, without waiting for
the owner's next event.

### Holding a request for a faster helper

With `cluster.offload_hold_for_faster_helper` on (the default), an owner that is
already generating does not always fill the second backend slot with its next
waiting request. If a lease is live, every lent slot is busy, and the helper is
predicted to finish that request sooner than the owner would (the owner's current
job plus this one, against the helper's remaining lent jobs plus this one), the
request keeps waiting in the router and goes to the helper on the master's next
answer. This only applies to the second slot: the owner never stops generating
because of it. The request goes to the owner as soon as the owner would otherwise
be idle, the master clears the lease, or the setting is switched off. Probe
leases and leases without measured speeds on both sides never hold.

### A helper's own work

When a node that is holding borrowed work receives a request of its own, it
finishes the borrowed jobs already inside its backend (up to the depth, so up to 2
by default), hands back any borrowed request it has not started with a `409
offload_returned` response, serves its own request, and stops accepting borrowed
work until its own queue is empty. The owner re-queues whatever came back and runs
it. A return is not recorded as a failed request. Each time a node's own request
waits behind borrowed work, the wait is written to the decision log.

### Decision log

Every lending decision is written to the `offload_decisions` table in the router
database, stamped with the router version that wrote it, and pruned after
`cluster.offload_decisions_retention`:

- `plan` rows on the master, one per owner and helper pair per decision: the
  trigger (`enqueued`, `completed`, `borrowed_completed`, `probe_due`, `tick`), held and backlog counts, the owner's drain time, the helper's switch and
  service time, whether the service time came from the helper's own fit or the
  owner's (`helper` or `owner_fallback`), the helper's idle time, the outcome
  (`granted`, `probe`, `skipped`) and the reason for a skip or a probe
  (`owner_unpriced`, `switch_unpriced`, `family_switch_unpriced`, `service_unpriced`, `cost_rejected`,
  `outranked`, `helper_not_accepting`, `helper_claimed`, `load_forbidden`,
  `context_too_small`), and the slots granted.
- `dispatch` rows on the owner: `lease_updated`, `lease_cleared`,
  `lease_refused`, `lent`, and `returned`, with the slots and how many requests
  were out at that moment, and `held_for_helper` with the owner's predicted
  finish, the owner's and helper's per-job times, and how long the request had
  waited.
- `dispatch` rows on the master: `relay_refused`, with the reason.
- `helper` rows on the helper: `native_waited_behind_borrowed`, with how many
  borrowed jobs were already in the backend and how long its own request waited
  before reaching the backend, and `borrowed_returned`, with whether the helper
  was already busy when the request arrived or its own work arrived afterwards.

The WebUI **Lending** tab gathers this log from every node. Repeated rows are
folded into one line with a count and time span, and one row shows every
variable of the decision. The same tab shows each node's build and whether it
runs the master's settings, the live leases, and the settings below.

The Nodes page lists each node's held requests: requests the router holds before
passing them to a backend, and requests currently lent to a helper. Each is marked
queued (waiting for a free backend slot), held (kept on purpose for a faster
helper) or lent. A request that comes back from a helper keeps the time it first
arrived. Requests that go straight to a backend are listed only under active requests.

A request kept for a faster helper is released as soon as the helper has taken more than its predicted finish plus one job to answer, and the owner checks the clock itself, so the release does not wait for another queue event. A lent request whose helper has not started answering after three times the predicted switch and job time plus 30 seconds is cut off and served by the owner. Leases with no measured speeds, such as probes, have no such limit.

### Loading the helper model

Each link has a **load if unloaded** flag. When it is set, a helper that holds a
different model may load the linked model to take lent work, and the load time is
part of the comparison above. When it is cleared, the helper takes lent work only
while the linked model, or a compatible [Jinja kwargs profile](Model-Configs-and-Routing#jinja-kwargs-profiles)
of it, is already loaded. A borrowed request that would still need
a load on arrival is handed back with `409 offload_returned`.

### Reloading the model borrowed work displaced

Serving a borrowed request can load the helper model, which evicts whatever that
helper already had loaded. Nothing restores that on its own: the helper keeps the
linked model until its own next request pays the switch cost again.

Each link also has a **restore after borrow** flag. When it is set, the helper
reloads the model it held before, once `cluster.offload_restore_delay` (default
`1.5s`) passes with no further borrowed work arriving on either lane and the node
has none of its own work running. If work is still running at that moment, it
checks again every `cluster.offload_restore_delay` until the node is quiet. A native request arriving first cancels the
pending restore instead of competing with it, and a run of consecutive borrowed
requests restores whatever was loaded before the run started, not an intermediate
model.

### Borrowed work yields to the helper's own requests

A borrowed request is handed back (`409 offload_returned`) when the helper receives
a request of its own, but only until the borrowed request claims the runtime. While
it is still waiting for a free runtime or for the helper model to load, it can be
taken back and the owner serves it itself. Once it holds the runtime and is
generating, it always finishes. A request handed back is never lent again.

If a helper shows no change in the requests lent to it for
`cluster.offload_lent_stall_timeout` (default `3m`), the master asks the helper
whether it still runs borrowed work. A helper that does keeps its large requests. A
helper that does not loses every request lent to it at once, and their owners serve
them. A helper running a build from before this check is treated as busy.

### Linking models that are not identical

A link asserts that the helper can answer for the owner. The router cannot verify
that. If the two really are different checkpoints, clients receive different output
for the same model ID and nothing flags it.

The picker labels every candidate using data the registry already carries. Same
weights means the model hash matches the anchor. Different weights means it does
not, and linking such a model for the first time requires an explicit
acknowledgement before the links can be saved.

### Upgrading from routing groups

Earlier releases stored symmetric routing groups, where every member could serve
every other member. On upgrade, each pair of members on different nodes becomes two
links, one per direction, with loading allowed and the old restore flag kept on the
link whose helper had it. Lending therefore behaves as before until an operator
clears the direction they do not want.

## LLM lending

LLM links follow every rule above. Two things are specific to text models.

**Eligibility.** A text model may be linked only if it serves requests one at a
time (`parallel` and `vllm.settings.max_number_sequences` both `1` or unset: a
config that serves concurrently is already outside the one-request-per-slot
discipline the queue assumes) and states a context window (`contextsize`, or a
vLLM config's `settings.max_model_length`). A multimodal model links only with
another multimodal model. An ineligible model is listed as a candidate but shown
disabled with the reason, never silently omitted. A linked model whose config
becomes ineligible is skipped at the next lease plan, not just at the next save.

**The context gate.** A helper is leased only if its context window can hold the
mean estimated size of the owner's queued requests. When a queued request is
withdrawn for lending and does not fit the leased helper, the owner runs it itself.
A model with no measured token profile has no size estimate, the same discipline
`cluster.scheduling_min_samples` already applies to cost fitting.

Token counts are estimated, never counted: the router divides the raw request
body size by a bytes-per-token ratio it measures from that model's own traffic,
pulled conservative by the ratio's own measured spread rather than a configured
margin. `cluster.scheduling_context_reserve` is only the floor on how much of the
window is reserved for the answer when the client states no `max_tokens`; the rest
comes from the same measured history.

A streaming (`stream: true`) request is queued but never withdrawn for lending:
the router only buffers a replayable body for a non-streaming request, so a stream
can never be handed to another node mid-flight.

A model with no text link is completely unaffected by any of this: no queue, no
gate, no lending.

## Guardian models

A text-only model cannot read images. A **guardian** is a multimodal model that
answers such requests instead. It is set in the Lending tab, per model, per node or
for the whole cluster. The most specific setting wins: model, then node, then
cluster. A guardian must be a multimodal text model.

The router reads the structure of the request body, never its text: an `image_url`,
`input_image` or `image` content part, or an Ollama `images` list. A request with
an image addressed to a text-only model is sent to its guardian before any backend
sees it. If a backend still refuses an image (HTTP 400 or 500 with a "not
supported" message), the request goes to the guardian instead of being retried.

The guardian shares the node's runtime. It waits for requests already running on
the text-only model to finish, loads, answers, and the text-only model is loaded
back after `cluster.offload_restore_delay` once the node is quiet. A guardian on
another node answers the request, but that node does not load its own model back.
A request with an image is never lent to a helper without vision.

## Model identity

Cluster records contain public and local IDs, node identity, source, configuration and asset hashes, backend family, capabilities, and availability.

Models with the same public ID and identical hashes are presented as one model. When hashes differ, the master adds a stable numeric suffix to the conflicting public ID.

Before forwarding, the master replaces the public ID with the selected slave's local ID. It rewrites model IDs in supported responses back to the public value.

A node reports decision support in `capabilities.decisions` (`{type, generates_text}`). The master routes `POST /v1/systemone` only to models that carry it, so nodes on router versions that predate decision support are never chosen for decision requests. A request without `model` picks among decision models across the cluster as described in [API Reference](API-Reference#decision-apis), and the master inserts the node-local ID before forwarding.

## Asset handling

`cluster.store_dir` stores registry state, recipes, benchmarks, configuration hashes, and analytics data when enabled.

`models.shared_dir` provides a shared asset location when configured. Model asset APIs resolve references by verified hashes, support bounded transfers, and record binding or substitution results.

File roots restrict the inventory that management operations can expose. Asset paths received from remote nodes are not trusted without the configured node relationship and hash validation.

## Split recipes

A master recipe can select components from different nodes. The master routes each request to the node that owns the required component and backend family.

Explicit recipe loading prepares the selected components. Request routing still checks node availability and keeps public model identity stable.

## Routing-only master

To keep inference off the master:

1. Create an empty directory for `models.config_dir`.
2. Leave `models.startup_model` empty.
3. Set `backend.mode: "llama_sdcpp"` so all local backend processes remain lazy.
4. Set `cluster.role: "master"` and list each permitted slave URL.
5. Do not create recipes with components assigned to the master.

The master still handles registry synchronization, authentication, routing, management operations, and any enabled analytics.
