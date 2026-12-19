import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Link, MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, request, type LibraryItem } from "../lib/api";
import Library from "./Library";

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

const item: LibraryItem = {
  id: 1,
  content_type: "video",
  title: "待分组收藏",
  cover_url: null,
  description: null,
  author_name: "测试",
  source_platform: null,
  duration_seconds: 10,
  views: 2,
  created_at: "2026-12-19T00:00:00Z",
  saved_at: "2026-12-19T00:00:00Z",
  group_id: null,
};

function defaultApi(path: string) {
  if (path.startsWith("/api/me/library")) return Promise.resolve({ items: [], total: 0 });
  if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
  return Promise.resolve({});
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

beforeEach(() => {
  mockedRequest.mockReset();
  mockedRequest.mockImplementation(defaultApi);
});

afterEach(cleanup);

function LocationProbe() {
  const location = useLocation();
  return (
    <>
      <div data-testid="location">{location.pathname + location.search}</div>
      <Link to="/library">favorites-link</Link>
    </>
  );
}

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <LocationProbe />
      <Routes>
        <Route path="/library" element={<Library />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("Library page", () => {
  it("reads the active tab from the URL and writes tab changes back", async () => {
    renderAt("/library?kind=like");
    expect(await screen.findByRole("heading", { name: "点赞" })).toBeTruthy();
    expect(screen.getByTestId("location").textContent).toBe("/library?kind=like");

    fireEvent.click(screen.getByRole("tab", { name: "收藏" }));
    await waitFor(() => expect(screen.getByTestId("location").textContent).toBe("/library"));
    expect(screen.getByRole("heading", { name: "收藏" })).toBeTruthy();

    fireEvent.click(screen.getByRole("tab", { name: "点赞" }));
    await waitFor(() => expect(screen.getByTestId("location").textContent).toBe("/library?kind=like"));
  });

  it("updates the tab when only the query string changes", async () => {
    renderAt("/library?kind=like");
    expect(await screen.findByRole("heading", { name: "点赞" })).toBeTruthy();

    fireEvent.click(screen.getByRole("link", { name: "favorites-link" }));
    await waitFor(() => expect(screen.getByTestId("location").textContent).toBe("/library"));
    expect(screen.getByRole("heading", { name: "收藏" })).toBeTruthy();
    expect(screen.getByRole("tab", { name: "收藏" }).getAttribute("aria-selected")).toBe("true");
  });

  it("removes a favorite after moving it out of the active group filter", async () => {
    let moved = false;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/me/library/1/group" && opts?.method === "POST") {
        moved = true;
        return Promise.resolve({ ok: true });
      }
      if (path.startsWith("/api/me/library?")) {
        const inNone = path.includes("group=none");
        if (inNone && moved) return Promise.resolve({ items: [], total: 0 });
        if (!inNone && !path.includes("group=all")) return Promise.resolve({ items: [], total: 0 });
        return Promise.resolve({ items: [item], total: 1 });
      }
      if (path.startsWith("/api/me/groups")) {
        return Promise.resolve({
          items: [{ id: 5, group_type: "favorite", name: "新分组", count: 0 }],
        });
      }
      return Promise.resolve({});
    });

    renderAt("/library");
    expect(await screen.findByText("待分组收藏")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "未分组" }));
    await waitFor(() =>
      expect(mockedRequest.mock.calls.some(([path]) => String(path).includes("group=none"))).toBe(true),
    );

    const select = (await screen.findByRole("combobox", { name: "待分组收藏 的分组" })) as HTMLSelectElement;
    await waitFor(() => expect(select.value).toBe(""));
    fireEvent.change(select, { target: { value: "5" } });

    await waitFor(() => expect(screen.queryByText("待分组收藏")).toBeNull());
    expect(screen.getByText("还没有内容")).toBeTruthy();
    expect(screen.getByRole("heading", { name: "还没有收藏" })).toBeTruthy();
    const post = mockedRequest.mock.calls.find(([path]) => path === "/api/me/library/1/group");
    expect(post?.[1]?.body).toEqual({ group_id: 5 });
  });

  it("searches the library after a short pause and clears the keyword", async () => {
    mockedRequest.mockImplementation((path: string) => {
      if (path.startsWith("/api/me/library?")) {
        if (path.includes("q=%E4%B8%8D%E5%AD%98%E5%9C%A8")) return Promise.resolve({ items: [], total: 0 });
        return Promise.resolve({ items: [item], total: 1 });
      }
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      return Promise.resolve({});
    });

    renderAt("/library");
    expect(await screen.findByText("待分组收藏")).toBeTruthy();
    const search = screen.getByRole("searchbox", { name: "搜索收藏" }) as HTMLInputElement;
    fireEvent.change(search, { target: { value: "不存在" } });

    expect(await screen.findByRole("heading", { name: "没有找到匹配的收藏" })).toBeTruthy();
    expect(screen.getByText("没有匹配内容")).toBeTruthy();
    expect(
      mockedRequest.mock.calls.some(([path]) => String(path).includes("q=%E4%B8%8D%E5%AD%98%E5%9C%A8")),
    ).toBe(true);

    fireEvent.click(screen.getByRole("button", { name: "清除关键词" }));
    await waitFor(() => expect(screen.getByText("待分组收藏")).toBeTruthy());
    expect(search.value).toBe("");
    expect(screen.getByText("1 条")).toBeTruthy();
    expect(mockedRequest.mock.calls.some(([path]) => String(path).endsWith("&q="))).toBe(false);

    fireEvent.change(search, { target: { value: "不存在" } });
    await waitFor(() =>
      expect(mockedRequest.mock.calls.filter(([path]) => String(path).includes("q=%E4%B8%8D%E5%AD%98%E5%9C%A8")).length).toBe(2),
    );
    fireEvent.keyDown(search, { key: "Escape" });
    expect(search.value).toBe("");
    await waitFor(() => expect(screen.getByText("待分组收藏")).toBeTruthy());
  });

  it("shows a retryable error state when loading fails", async () => {
    let fails = true;
    mockedRequest.mockImplementation((path: string) => {
      if (path.startsWith("/api/me/library?")) {
        if (fails) return Promise.reject(new ApiError(503, "unavailable", "收藏读取失败测试"));
        return Promise.resolve({ items: [item], total: 1 });
      }
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      return Promise.resolve({});
    });

    renderAt("/library");
    expect(await screen.findByText("收藏读取失败测试")).toBeTruthy();
    const retry = screen.getByRole("button", { name: "重试" });
    fails = false;
    fireEvent.click(retry);
    expect(await screen.findByText("待分组收藏")).toBeTruthy();
    expect(screen.queryByText("收藏读取失败测试")).toBeNull();
  });

  it("syncs search keywords and group filters with the URL", async () => {
    mockedRequest.mockImplementation((path: string) => {
      if (path.startsWith("/api/me/library?")) return Promise.resolve({ items: [], total: 0 });
      if (path.startsWith("/api/me/groups")) {
        return Promise.resolve({
          items: [{ id: 5, group_type: "favorite", name: "新分组", count: 2 }],
        });
      }
      return Promise.resolve({});
    });

    renderAt("/library?q=" + encodeURIComponent("旧词") + "&group=none");
    const search = screen.getByRole("searchbox", { name: "搜索收藏" }) as HTMLInputElement;
    expect(search.value).toBe("旧词");
    await waitFor(() =>
      expect(
        mockedRequest.mock.calls.some(
          ([path]) =>
            String(path).includes("group=none") &&
            String(path).includes(`q=${encodeURIComponent("旧词")}`),
        ),
      ).toBe(true),
    );

    fireEvent.change(search, { target: { value: "新词" } });
    await waitFor(() =>
      expect(decodeURIComponent(screen.getByTestId("location").textContent ?? "")).toContain("q=新词"),
    );
    expect(decodeURIComponent(screen.getByTestId("location").textContent ?? "")).toContain("group=none");

    fireEvent.click(screen.getByRole("button", { name: "全部" }));
    await waitFor(() =>
      expect(screen.getByTestId("location").textContent).not.toContain("group="),
    );
    expect(decodeURIComponent(screen.getByTestId("location").textContent ?? "")).toContain("q=新词");

    fireEvent.click(screen.getByRole("button", { name: "清空搜索" }));
    await waitFor(() => expect(screen.getByTestId("location").textContent).not.toContain("q="));
  });

  it("loads the next page only once when load more is clicked twice", async () => {
    const second = deferred<{ items: LibraryItem[]; total: number }>();
    let page2Calls = 0;
    mockedRequest.mockImplementation((path: string) => {
      if (path.startsWith("/api/me/library?")) {
        if (path.includes("page=2")) {
          page2Calls += 1;
          return second.promise;
        }
        return Promise.resolve({ items: [item], total: 30 });
      }
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      return Promise.resolve({});
    });

    renderAt("/library");
    expect(await screen.findByText("待分组收藏")).toBeTruthy();
    const button = screen.getByRole("button", { name: "加载更多" });
    fireEvent.click(button);
    fireEvent.click(button);
    await waitFor(() => expect(page2Calls).toBe(1));
    expect((button as HTMLButtonElement).disabled).toBe(true);

    second.resolve({ items: [{ ...item, id: 2, title: "第二页收藏" }], total: 30 });
    expect(await screen.findByText("第二页收藏")).toBeTruthy();
    expect(page2Calls).toBe(1);
    await waitFor(() => expect(screen.getByRole("button", { name: "加载更多" })).toBeTruthy());
  });

  it("disables the group select while a move request is pending", async () => {
    const pending = deferred<{ ok: boolean }>();
    let posts = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string }) => {
      if (path === "/api/me/library/1/group" && opts?.method === "POST") {
        posts += 1;
        return pending.promise;
      }
      if (path.startsWith("/api/me/library?")) return Promise.resolve({ items: [item], total: 1 });
      if (path.startsWith("/api/me/groups")) {
        return Promise.resolve({
          items: [{ id: 5, group_type: "favorite", name: "新分组", count: 1 }],
        });
      }
      return Promise.resolve({});
    });

    renderAt("/library");
    const select = (await screen.findByRole("combobox", { name: "待分组收藏 的分组" })) as HTMLSelectElement;
    fireEvent.change(select, { target: { value: "5" } });
    await waitFor(() => expect(posts).toBe(1));
    expect(select.disabled).toBe(true);
    fireEvent.change(select, { target: { value: "" } });
    expect(posts).toBe(1);

    pending.resolve({ ok: true });
    expect(await screen.findByText("已移动到新分组")).toBeTruthy();
    await waitFor(() => expect(select.disabled).toBe(false));
    expect(select.value).toBe("5");
  });

  it("shows an error and restores the select when moving a favorite fails", async () => {
    mockedRequest.mockImplementation((path: string, opts?: { method?: string }) => {
      if (path === "/api/me/library/1/group" && opts?.method === "POST") {
        return Promise.reject(new Error("boom"));
      }
      if (path.startsWith("/api/me/library?")) return Promise.resolve({ items: [item], total: 1 });
      if (path.startsWith("/api/me/groups")) {
        return Promise.resolve({
          items: [{ id: 5, group_type: "favorite", name: "新分组", count: 0 }],
        });
      }
      return Promise.resolve({});
    });

    renderAt("/library");
    const select = (await screen.findByRole("combobox", { name: "待分组收藏 的分组" })) as HTMLSelectElement;
    await waitFor(() => expect(select.value).toBe(""));
    fireEvent.change(select, { target: { value: "5" } });

    expect(await screen.findByRole("alert")).toHaveProperty("textContent", "移动分组失败，请重试");
    expect(select.value).toBe("");
    expect(screen.getByText("待分组收藏")).toBeTruthy();
  });
});
