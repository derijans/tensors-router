export class ActionAbandonedError extends Error {
  constructor() {
    super("The action was not confirmed with an admin token.");
  }
}

export class AdminTokenRefusedError extends Error {
  constructor() {
    super("The router did not accept this admin token.");
  }
}

export interface AdminTokenKeeperParts {
  askForToken: (reason: string) => Promise<string>;
  isRefusal: (error: unknown) => boolean;
}

export interface AdminTokenKeeper {
  forget: () => void;
  runWithoutAsking: <T>(action: (token: string) => Promise<T>) => Promise<T>;
  run: <T>(action: (token: string) => Promise<T>) => Promise<T>;
}

export function createAdminTokenKeeper(parts: AdminTokenKeeperParts): AdminTokenKeeper {
  let keptToken = "";

  async function attempt<T>(action: (token: string) => Promise<T>): Promise<T> {
    try {
      return await action(keptToken);
    } catch (error) {
      if (parts.isRefusal(error)) {
        keptToken = "";
      }
      throw error;
    }
  }

  return {
    forget: () => {
      keptToken = "";
    },
    runWithoutAsking: attempt,
    run: async action => {
      try {
        return await attempt(action);
      } catch (error) {
        if (!parts.isRefusal(error)) {
          throw error;
        }
        const typed = await parts.askForToken(error instanceof Error ? error.message : "");
        if (!typed) {
          throw new ActionAbandonedError();
        }
        keptToken = typed;
        return attempt(action).catch((repeated: unknown) => {
          throw parts.isRefusal(repeated) ? new AdminTokenRefusedError() : repeated;
        });
      }
    }
  };
}
