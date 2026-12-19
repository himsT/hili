import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { request } from "../lib/api";
import History from "./History";

vi.mock("../lib/session", () => {
  const current = { token: "token", account: { uid: 1 } };
  return {
    useSession: () => ({
      current,
      profileId: "profile-1",
      site: null,
    }),
  };
});

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    request: vi.fn(),
  };
});

const mockedRequest = vi.mocked(request);

const items = [
  {
    id: 1,
    content_type: "video",
    title: "第一条历史",
    cover_url: null,
    description: null,
    author_name: "作者甲",
    source_platform: null,
    duration_seconds: 100,
    views: 3,
    created_at: "2026-12-19T00:00:00Z",
    position_seconds: 20,
    progress: 0.2,
    updated_at: "2026-12-19T00:00:00Z",
  },
  {
    id: 2,
    content_type: "video",
    title: "第二条历史",
    cover_url: null,
    description: null,
    author_name: "作者乙",
    source_platform: null,
    duration_seconds: 100,
    views: 1,
    created_at: "2026-12-19T00:00:00Z",
    position_seconds: 50,
    progress: 0.5,
    updated_at: "2026-12-19T00:01:00Z",
  },
];

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

beforeEach(() => {
  mockedRequest.mockReset();
  mockedRequest.mockImplementation((path: string, opts?: { method?: string }) => {
    if (path.startsWith("/api/me/history?") && !opts?.method) {
      return Promise.resolve({ items, total: 2 });
    }
    if (path === "/api/me/history/1" && opts?.method === "DELETE") {
      return Promise.resolve(undefined);
    }
    if (path === "/api/me/history" && opts?.method === "DELETE") {
      return Promise.resolve({ cleared: 1 });
    }
    return Promise.resolve({});
  });
  vi.spyOn(window, "confirm").mockReturnValue(true);
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("History page", () => {
  it("requests the next history page once when load more is double clicked", async () => {
    const second = deferred<{ items: typeof items; total: number }>();
    let page2Calls = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string }) => {
      if (path.includes("page=2")) {
        page2Calls += 1;
        return second.promise;
      }
      if (path.startsWith("/api/me/history?") && !opts?.method) {
        return Promise.resolve({ items: [items[0]], total: 30 });
      }
      return Promise.resolve({});
    });

    render(
      <MemoryRouter>
        <History />
      </MemoryRouter>,
    );
    expect(await screen.findByText("第一条历史")).toBeTruthy();
    const button = screen.getByRole("button", { name: "加载更多" });
    fireEvent.click(button);
    fireEvent.click(button);
    await waitFor(() => expect(page2Calls).toBe(1));
    second.resolve({ items: [{ ...items[0], id: 9, title: "第二页历史" }], total: 30 });
    expect(await screen.findByText("第二页历史")).toBeTruthy();
    expect(page2Calls).toBe(1);
  });

  it("removes one entry and clears the rest", async () => {
    render(
      <MemoryRouter>
        <History />
      </MemoryRouter>,
    );
    expect(await screen.findByText("第一条历史")).toBeTruthy();
    expect(screen.getByText("2 条")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "移除 第一条历史" }));
    await waitFor(() => expect(screen.queryByText("第一条历史")).toBeNull());
    expect(screen.getByText("1 条")).toBeTruthy();
    expect(mockedRequest).toHaveBeenCalledWith(
      "/api/me/history/1",
      expect.objectContaining({ method: "DELETE" }),
    );

    fireEvent.click(screen.getByRole("button", { name: /清空历史/ }));
    await waitFor(() =>
      expect(screen.getByRole("heading", { name: "还没有观看记录" })).toBeTruthy(),
    );
    expect(screen.queryByText("第二条历史")).toBeNull();
    expect(mockedRequest).toHaveBeenCalledWith(
      "/api/me/history",
      expect.objectContaining({ method: "DELETE" }),
    );
    expect(await screen.findByText("观看历史已清空")).toBeTruthy();
  });
});
