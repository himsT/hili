import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, request } from "./api";

afterEach(() => vi.unstubAllGlobals());

describe("request unauthorized handling", () => {
  it("announces an expired session only when a token was sent", async () => {
    const listener = vi.fn();
    window.addEventListener("hili:unauthorized", listener);
    const fetchMock = vi.fn(async () => new Response(JSON.stringify({ error: { code: "unauthorized", message: "请先登录" } }), { status: 401 }));
    vi.stubGlobal("fetch", fetchMock);

    await expect(request("/api/me/library", { token: "expired-token" })).rejects.toBeInstanceOf(ApiError);
    expect(listener).toHaveBeenCalledTimes(1);
    expect((listener.mock.calls[0][0] as CustomEvent).detail).toEqual({ token: "expired-token" });

    await expect(request("/api/auth/login", { method: "POST", body: {} })).rejects.toBeInstanceOf(ApiError);
    expect(listener).toHaveBeenCalledTimes(1);
    window.removeEventListener("hili:unauthorized", listener);
  });
});
