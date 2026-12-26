import { describe, expect, it, vi } from "vitest";
import { ActionAbandonedError, AdminTokenRefusedError, createAdminTokenKeeper } from "../features/admin-token/admin-token-keeper";

class Refused extends Error {}

function routerAccepting(validToken: string) {
  const received: string[] = [];
  return {
    received,
    action: (token: string): Promise<string> => {
      received.push(token);
      return token === validToken ? Promise.resolve("done") : Promise.reject(new Refused("needs an admin token"));
    }
  };
}

function keeperAnswering(...typed: string[]) {
  const askForToken = vi.fn<(reason: string) => Promise<string>>(() => Promise.resolve(typed.shift() ?? ""));
  return {askForToken, keeper: createAdminTokenKeeper({askForToken, isRefusal: error => error instanceof Refused})};
}

describe("admin token keeper", () => {
  it("asks once, repeats the action once and keeps the accepted token", async () => {
    const router = routerAccepting("valid");
    const {keeper, askForToken} = keeperAnswering("valid");
    await expect(keeper.run(router.action)).resolves.toBe("done");
    await expect(keeper.run(router.action)).resolves.toBe("done");
    expect(router.received).toEqual(["", "valid", "valid"]);
    expect(askForToken).toHaveBeenCalledExactlyOnceWith("needs an admin token");
  });

  it("does not loop on a wrong token and forgets it", async () => {
    const router = routerAccepting("valid");
    const {keeper, askForToken} = keeperAnswering("wrong", "wrong again");
    await expect(keeper.run(router.action)).rejects.toBeInstanceOf(AdminTokenRefusedError);
    expect(askForToken).toHaveBeenCalledOnce();
    await expect(keeper.runWithoutAsking(router.action)).rejects.toBeInstanceOf(Refused);
    expect(router.received).toEqual(["", "wrong", ""]);
  });

  it("forgets a kept token that the router stops accepting", async () => {
    const {keeper} = keeperAnswering("valid");
    await keeper.run(routerAccepting("valid").action);
    const rotated = routerAccepting("rotated");
    await expect(keeper.runWithoutAsking(rotated.action)).rejects.toBeInstanceOf(Refused);
    await expect(keeper.runWithoutAsking(rotated.action)).rejects.toBeInstanceOf(Refused);
    expect(rotated.received).toEqual(["valid", ""]);
  });

  it("forgets the token on logout", async () => {
    const router = routerAccepting("valid");
    const {keeper} = keeperAnswering("valid");
    await keeper.run(router.action);
    keeper.forget();
    await expect(keeper.runWithoutAsking(router.action)).rejects.toBeInstanceOf(Refused);
  });

  it("does not repeat the action when no token is typed", async () => {
    const router = routerAccepting("valid");
    await expect(keeperAnswering("").keeper.run(router.action)).rejects.toBeInstanceOf(ActionAbandonedError);
    expect(router.received).toEqual([""]);
  });

  it("passes other errors on without asking", async () => {
    const {keeper, askForToken} = keeperAnswering("valid");
    await expect(keeper.run(() => Promise.reject(new Error("no space")))).rejects.toThrow("no space");
    expect(askForToken).not.toHaveBeenCalled();
  });
});
