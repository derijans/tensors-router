export interface OverviewLoaderParts<T> {
  fetchOverview: (nodeID: string) => Promise<T>;
  show: (overview: T) => void;
  showFailure: (error: unknown) => void;
}

export interface OverviewLoader {
  load: (nodeID: string) => Promise<void>;
  dropRunning: () => void;
}

export function createOverviewLoader<T>(parts: OverviewLoaderParts<T>): OverviewLoader {
  let latestRequest = 0;
  return {
    dropRunning: () => {
      latestRequest++;
    },
    load: async nodeID => {
      const request = ++latestRequest;
      const isLatest = (): boolean => request === latestRequest;
      try {
        const overview = await parts.fetchOverview(nodeID);
        if (isLatest()) {
          parts.show(overview);
        }
      } catch (error) {
        if (isLatest()) {
          parts.showFailure(error);
        }
      }
    }
  };
}
