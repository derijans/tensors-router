import type { AppState, LaneKind, Options, PaletteComponentPayload } from "../types";

export function emptyLanes(): Record<LaneKind, PaletteComponentPayload | null> {
  return {
    text: null,
    image: null,
    embeddings: null,
    voice: null,
    music: null
  };
}

export function emptyLaneTargets(): Record<LaneKind, string> {
  return {
    text: "",
    image: "",
    embeddings: "",
    voice: "",
    music: ""
  };
}

export function emptyLaneOptions(): Record<LaneKind, Options> {
  return {
    text: {},
    image: {},
    embeddings: {},
    voice: {},
    music: {}
  };
}

export const state: AppState = {
  inventory: null,
  routingLinks: {image: null, text: null},
  router: null,
  nodeSnapshots: {},
  overview: {
    period: "24h",
    analytics: null,
    error: ""
  },
  search: {
    query: "",
    activeIndex: 0
  },
  nodes: {
    expanded: [],
    byNode: {}
  },
  models: {
    activeSubtab: "models",
    configNodeIDs: [],
    fileNodeIDs: [],
    modelSearch: "",
    enabledFilter: "all",
    backendFilter: "",
    capabilityFilter: "",
    fileSearch: "",
    fileRoleFilter: "",
    fileExtensionFilter: "",
    fileHashFilter: "all",
    initialized: false,
    columnChoices: {},
    roomForEveryColumn: false,
    memoryFit: {},
    waitingConversions: []
  },
  benchmark: {
    modelKey: "",
    type: "general",
    sections: ["runtime", "llm", "embed", "image", "voice", "music"],
    record: null,
    running: false,
    error: ""
  },
  analytics: {
    query: {
      period: "24h"
    },
    data: null,
    loading: false,
    error: "",
    showDetails: false
  },
  loadCaptures: {
    query: {node_ids: [], status: "", kind: "", backend: ""},
    data: null,
    attempts: [],
    nextCursor: "",
    detail: null,
    output: [],
    outputCursor: 0,
    outputMore: false,
    loading: false,
    error: ""
  },
  loadErrors: {
    records: [],
    enabled: false,
    selectedID: "",
    nodeErrors: [],
    loading: false,
    error: ""
  },
  webuis: {
    data: null,
    filter: "",
    loading: false,
    error: "",
    action: ""
  },
  security: {
    nodeID: "",
    local: null,
    remote: null,
    loading: false,
    error: "",
    action: ""
  },
  backendRuntimes: {
    nodeID: "",
    overview: null,
    failure: null,
    loading: false,
    notImported: [],
    actionErrors: {},
    fullHistories: [],
    byNode: {},
    uploads: []
  },
  downloads: {
    available: false,
    capabilities: null,
    nodeID: "",
    plan: null,
    selectedPlanFiles: [],
    library: null,
    search: [],
    searchStatus: "idle",
    searchError: "",
    searchQuery: "",
    selectedRepository: "",
    nextCursor: "",
    filterTab: "main",
    filters: [],
    expandedFilterGroups: [],
    observedFilters: [],
    candidates: [],
    finderMessage: "",
    modelHandoff: null,
    error: "",
    pollError: ""
  },
  activeTab: "overview",
  activeCookMode: "quick",
  activePalette: "configs",
  simpleCook: {
    nodeID: "",
    configID: "",
    fields: {},
    cleanFields: {},
    cleanID: "",
    mode: "edit",
    fieldFilter: "",
    openSections: [],
    sidebar: null
  },
  constructor: {
    lanes: emptyLanes(),
    targetNodes: emptyLaneTargets(),
    laneOptions: emptyLaneOptions(),
    backendMode: "kobold",
    backendTouched: false,
    options: {},
    fieldEditor: null,
    fieldPresets: [],
    showUsedAll: false,
    showOptionsAll: false,
    cleanSnapshot: ""
  },
  operations: {},
  conversionWarnings: {},
  acceptedConversionSignature: "",
  palettePayloads: {}
};
