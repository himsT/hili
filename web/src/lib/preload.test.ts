import { describe, expect, it } from "vitest";
import { routePreloadKey } from "./preload";

describe("route preload keys", () => {
  it("maps primary routes and dynamic prefixes to chunks", () => {
    expect(routePreloadKey("/")).toBeNull();
    expect(routePreloadKey("/rank")).toBe("rank");
    expect(routePreloadKey("/settings")).toBe("settings");
    expect(routePreloadKey("/messages/2")).toBe("messages");
    expect(routePreloadKey("/v/4")).toBe("watch");
    expect(routePreloadKey("/v/4/stats")).toBe("stats");
    expect(routePreloadKey("/u/1")).toBe("space");
    expect(routePreloadKey("/publish/post")).toBe("publish-post");
    expect(routePreloadKey("/publish/post/9")).toBe("publish-post");
    expect(routePreloadKey("/publish/video/8")).toBe("edit-video");
    expect(routePreloadKey("/admin/settings")).toBe("admin-settings");
    expect(routePreloadKey("/not-found")).toBeNull();
  });
});
