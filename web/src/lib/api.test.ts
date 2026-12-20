import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, request } from "./api";

afterEach(() => {
  vi.unstubAllGlobals();
  delete window.__hiliBoot;
});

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
describe("boot prefetch", () => {
  it("consumes a matching prefetched response once and falls back to fetch", async () => {
    const fetchMock = vi.fn(async () => new Response(JSON.stringify({ ok: true }), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    let available = true;
    const take = vi.fn((path: string, token?: string, profileId?: string) => {
      if (!available || path !== "/api/site" || token !== "" || profileId !== "") return null;
      available = false;
      return Promise.resolve(new Response(JSON.stringify({ site_name: "prefetched" }), { status: 200 }));
    });
    window.__hiliBoot = { take };
    try {
      const data = await request<{ site_name: string }>("/api/site");
      expect(data.site_name).toBe("prefetched");
      expect(fetchMock).not.toHaveBeenCalled();
      expect(take).toHaveBeenCalledWith("/api/site", "", "");

      const second = await request<{ ok: boolean }>("/api/site");
      expect(second.ok).toBe(true);
      expect(fetchMock).toHaveBeenCalledTimes(1);
    } finally {
      delete window.__hiliBoot;
    }
  });

  it("keeps explicit cache options on the normal fetch path", async () => {
    const fetchMock = vi.fn(async () => new Response(JSON.stringify({ ok: true }), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    const take = vi.fn(() => Promise.resolve(new Response("{}", { status: 200 })));
    window.__hiliBoot = { take };
    try {
      await request("/api/site", { cache: "no-store" });
      expect(take).not.toHaveBeenCalled();
      expect(fetchMock).toHaveBeenCalledTimes(1);
    } finally {
      delete window.__hiliBoot;
    }
  });
});
