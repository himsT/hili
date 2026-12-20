import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, request } from "../lib/api";
import Settings from "./Settings";

const session = vi.hoisted(() => ({
  current: {
    token: "token-a",
    account: { uid: 1, username: "alice", global_settings: {} },
    profiles: [],
    default_profile_id: "p1",
  } as Record<string, unknown>,
  profileId: "p1",
}));

vi.mock("../lib/session", () => ({
  useSession: () => ({
    current: session.current,
    profileId: session.profileId,
    site: null,
    sessions: [session.current],
    logout: vi.fn(),
    switchAccount: vi.fn(),
    selectProfile: vi.fn(),
    setAccount: vi.fn(),
    setProfiles: vi.fn(),
    setToken: vi.fn(),
    refresh: vi.fn(),
  }),
}));

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    request: vi.fn(),
  };
});

const mockedRequest = vi.mocked(request);

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

class FakeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}

beforeEach(() => {
  vi.stubGlobal("IntersectionObserver", FakeObserver);
  session.current = {
    token: "token-a",
    account: { uid: 1, username: "alice", global_settings: {} },
    profiles: [],
    default_profile_id: "p1",
  };
  mockedRequest.mockReset();
  mockedRequest.mockImplementation((path: string) => {
    if (path === "/api/me/not-interested") return Promise.resolve({ count: 0 });
    if (path === "/api/emojis") return Promise.resolve({ items: [] });
    if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
    if (path === "/api/me/keys") return Promise.resolve({ keys: [] });
    if (path.startsWith("/api/logs")) return Promise.resolve({ logs: [], total: 0 });
    if (path === "/api/me/triggers") return Promise.resolve({ items: [] });
    if (path === "/api/me/sessions") return Promise.resolve({ items: [] });
    return Promise.resolve({});
  });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/settings"]}>
      <Settings />
    </MemoryRouter>,
  );
}

describe("Settings page", () => {
  it("keeps the index order aligned with the rendered sections", () => {
    const { container } = renderPage();
    const indexOrder = Array.from(
      container.querySelectorAll<HTMLButtonElement>(".settings-index button"),
    ).map((btn) => btn.dataset.section);
    const sectionOrder = Array.from(
      container.querySelectorAll<HTMLElement>(".setting-section"),
    ).map((section) => section.id);
    expect(indexOrder).toEqual(sectionOrder);
    expect(indexOrder).toEqual([
      "account",
      "space",
      "emoji",
      "profiles",
      "api",
      "groups",
      "triggers",
      "playback",
      "privacy",
      "logs",
    ]);
  });

  it("marks the active section in the settings index", () => {
    const original = Element.prototype.scrollIntoView;
    const scrollIntoView = vi.fn();
    Element.prototype.scrollIntoView = scrollIntoView;
    try {
      const { container } = renderPage();
      const account = container.querySelector<HTMLButtonElement>(
        '.settings-index button[data-section="account"]',
      );
      const logs = container.querySelector<HTMLButtonElement>(
        '.settings-index button[data-section="logs"]',
      );
      expect(account?.getAttribute("aria-current")).toBe("true");
      expect(logs?.getAttribute("aria-current")).toBeNull();
      fireEvent.click(logs!);
      expect(logs?.getAttribute("aria-current")).toBe("true");
      expect(account?.getAttribute("aria-current")).toBeNull();
      expect(scrollIntoView).toHaveBeenCalledWith({ behavior: "smooth", block: "start" });
    } finally {
      Element.prototype.scrollIntoView = original;
    }
  });

  it("starts a fresh global settings queue after switching accounts", async () => {
    const oldPatch = deferred<{ account: unknown }>();
    const newPatch = deferred<{ account: unknown }>();
    const patches: { token: string; body: Record<string, unknown> }[] = [];
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; token?: string; body?: unknown }) => {
      if (path === "/api/me/settings" && opts?.method === "PATCH") {
        const body = opts.body as Record<string, unknown>;
        patches.push({ token: opts.token ?? "", body });
        return opts.token === "token-a" ? oldPatch.promise : newPatch.promise;
      }
      if (path === "/api/me/not-interested") return Promise.resolve({ count: 0 });
      if (path === "/api/emojis") return Promise.resolve({ items: [] });
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      if (path === "/api/me/keys") return Promise.resolve({ keys: [] });
      if (path.startsWith("/api/logs")) return Promise.resolve({ logs: [], total: 0 });
      if (path === "/api/me/triggers") return Promise.resolve({ items: [] });
      if (path === "/api/me/sessions") return Promise.resolve({ items: [] });
      return Promise.resolve({});
    });

    const view = renderPage();
    fireEvent.click(screen.getByRole("switch", { name: "自动播放" }));
    await waitFor(() => expect(patches).toHaveLength(1));
    expect(patches[0]).toEqual({ token: "token-a", body: { player_autoplay: false } });

    session.current = {
      token: "token-b",
      account: { uid: 2, username: "bob", global_settings: {} },
      profiles: [],
      default_profile_id: "p2",
    };
    view.rerender(
      <MemoryRouter initialEntries={["/settings"]}>
        <Settings />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole("switch", { name: "显示弹幕" }));
    await waitFor(() => expect(patches).toHaveLength(2));
    expect(patches[1]).toEqual({ token: "token-b", body: { danmaku_enabled: false } });

    oldPatch.reject(new ApiError(503, "unavailable", "旧账号保存失败"));
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.queryByText("旧账号保存失败")).toBeNull();

    newPatch.resolve({
      account: { uid: 2, username: "bob", global_settings: { danmaku_enabled: false } },
    });
    await waitFor(() => expect(patches).toHaveLength(2));
  });

  it("ignores a delayed key deletion refresh after switching accounts", async () => {
    vi.spyOn(window, "confirm").mockReturnValue(true);
    const deleted = deferred<unknown>();
    const keyGets: string[] = [];
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; token?: string }) => {
      if (path === "/api/me/keys" && !opts?.method) {
        keyGets.push(opts?.token ?? "");
        if (opts?.token === "token-a") {
          return Promise.resolve({
            keys: [{ slot: 1, present: true, note: "alice-key", created_at: "2026-12-19T00:00:00Z" }],
          });
        }
        return Promise.resolve({
          keys: [{ slot: 1, present: true, note: "bob-key", created_at: "2026-12-19T00:00:00Z" }],
        });
      }
      if (path === "/api/me/keys/1" && opts?.method === "DELETE") {
        return deleted.promise;
      }
      if (path === "/api/me/not-interested") return Promise.resolve({ count: 0 });
      if (path === "/api/emojis") return Promise.resolve({ items: [] });
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      if (path.startsWith("/api/logs")) return Promise.resolve({ logs: [], total: 0 });
      if (path === "/api/me/triggers") return Promise.resolve({ items: [] });
      if (path === "/api/me/sessions") return Promise.resolve({ items: [] });
      return Promise.resolve({});
    });

    const view = renderPage();
    const note = (await screen.findByLabelText("第 1 把密钥备注")) as HTMLInputElement;
    await waitFor(() => expect(note.value).toBe("alice-key"));
    fireEvent.click(screen.getByRole("button", { name: "删除" }));

    session.current = {
      token: "token-b",
      account: { uid: 2, username: "bob", global_settings: {} },
      profiles: [],
      default_profile_id: "p2",
    };
    view.rerender(
      <MemoryRouter initialEntries={["/settings"]}>
        <Settings />
      </MemoryRouter>,
    );
    const noteB = (await screen.findByLabelText("第 1 把密钥备注")) as HTMLInputElement;
    await waitFor(() => expect(noteB.value).toBe("bob-key"));

    deleted.resolve(undefined);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect((screen.getByLabelText("第 1 把密钥备注") as HTMLInputElement).value).toBe("bob-key");
    expect(keyGets.filter((token) => token === "token-a")).toHaveLength(1);
  });

  it("applies space quick themes to the three background fields", async () => {
    session.current = {
      token: "token-a",
      account: {
        uid: 1,
        username: "alice",
        global_settings: {},
        avatar_url: "",
        bio: "",
        space_settings: { upper_bg: "#eef3f8", lower_bg: "#fafcff", overall_bg: "" },
      },
      profiles: [],
      default_profile_id: "p1",
    };
    renderPage();
    const mist = await screen.findByRole("button", { name: "晨雾主题：清透蓝灰" });
    expect(mist.getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(screen.getByRole("button", { name: "暖砂主题：柔和米色" }));
    expect((screen.getByLabelText("空间上部背景") as HTMLInputElement).value).toBe("#f8f4ec");
    expect((screen.getByLabelText("空间下部背景") as HTMLInputElement).value).toBe("#fffdf9");
    expect((screen.getByLabelText("空间整体背景") as HTMLInputElement).value).toBe("");
    expect(screen.getByRole("button", { name: "暖砂主题：柔和米色" }).getAttribute("aria-pressed")).toBe("true");
  });

  it("groups all log actions in the filter and translates log rows", async () => {
    mockedRequest.mockImplementation((path: string) => {
      if (path === "/api/me/not-interested") return Promise.resolve({ count: 0 });
      if (path === "/api/emojis") return Promise.resolve({ items: [] });
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      if (path === "/api/me/keys") return Promise.resolve({ keys: [] });
      if (path.startsWith("/api/logs")) {
        return Promise.resolve({
          logs: [
            {
              id: 1,
              action: "video.update",
              target_type: "video",
              target_id: 8,
              detail: {},
              ip_address: "127.0.0.1",
              created_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 1,
        });
      }
      if (path === "/api/me/triggers") return Promise.resolve({ items: [] });
      if (path === "/api/me/sessions") return Promise.resolve({ items: [] });
      return Promise.resolve({});
    });
    renderPage();
    const filter = (await screen.findByLabelText("日志动作筛选")) as HTMLSelectElement;
    expect(filter.querySelectorAll("optgroup").length).toBe(3);
    expect(filter.querySelector('option[value="video.update"]')?.textContent).toBe("编辑视频信息");
    expect(filter.querySelector('option[value="admin.user_bulk_disable"]')?.textContent).toBe("批量封禁账号");
    expect(filter.querySelector('option[value="account.space_change"]')?.textContent).toBe("编辑空间");
    await waitFor(() =>
      expect(document.querySelector(".log-table td.action")?.textContent).toBe("编辑视频信息"),
    );
    const cells = document.querySelectorAll(".log-table tbody tr td");
    expect(cells[2]?.textContent).toContain("稿件 / 8");
  });

  it("validates space backgrounds and syncs color pickers", async () => {
    renderPage();
    const upper = (await screen.findByLabelText("空间上部背景")) as HTMLInputElement;
    const save = screen.getByRole("button", { name: "保存空间" }) as HTMLButtonElement;
    fireEvent.change(upper, { target: { value: "not a color" } });
    expect(screen.getByText(/格式不支持/)).toBeTruthy();
    expect(upper.getAttribute("aria-invalid")).toBe("true");
    expect(save.disabled).toBe(true);

    const picker = screen.getByLabelText("空间上部背景取色") as HTMLInputElement;
    fireEvent.change(picker, { target: { value: "#123456" } });
    expect(upper.value).toBe("#123456");
    expect(screen.queryByText(/格式不支持/)).toBeNull();
    expect(save.disabled).toBe(false);
  });

  it("searches settings, jumps with the keyboard and flashes the target row", () => {
    const original = Element.prototype.scrollIntoView;
    const scrollIntoView = vi.fn();
    Element.prototype.scrollIntoView = scrollIntoView;
    try {
      renderPage();
      const input = screen.getByLabelText("搜索设置项") as HTMLInputElement;
      fireEvent.change(input, { target: { value: "自动播放" } });
      const results = screen.getByRole("listbox", { name: "设置搜索结果" });
      expect(results.querySelectorAll('[role="option"]')).toHaveLength(1);
      expect(screen.getByRole("option", { name: /自动播放/ }).textContent).toContain("播放");

      fireEvent.keyDown(input, { key: "ArrowDown" });
      expect(input.getAttribute("aria-activedescendant")).toBe("settings-search-option-0");
      fireEvent.keyDown(input, { key: "Enter" });

      const label = Array.from(document.querySelectorAll("#playback .label")).find(
        (el) => el.textContent?.trim() === "自动播放",
      );
      const row = label?.closest(".setting-row") as HTMLElement;
      expect(row.getAttribute("data-search-hit")).toBe("true");
      expect(document.activeElement).toBe(row);
      expect(
        document.querySelector('.settings-index button[data-section="playback"]')?.getAttribute("aria-current"),
      ).toBe("true");
      expect(scrollIntoView).toHaveBeenCalledWith({ behavior: "auto", block: "center" });
      expect(screen.queryByRole("listbox", { name: "设置搜索结果" })).toBeNull();
    } finally {
      Element.prototype.scrollIntoView = original;
    }
  });

  it("shows an empty search state and clears it with Escape", () => {
    renderPage();
    const input = screen.getByLabelText("搜索设置项") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "没有这个设置项" } });
    expect(screen.getByText(/没有找到/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "清空搜索" }));
    expect(input.value).toBe("");
    expect(screen.queryByText(/没有找到/)).toBeNull();

    fireEvent.change(input, { target: { value: "播放" } });
    expect(screen.getByRole("listbox", { name: "设置搜索结果" })).toBeTruthy();
    fireEvent.keyDown(input, { key: "Escape" });
    expect(screen.queryByRole("listbox", { name: "设置搜索结果" })).toBeNull();
    expect(input.value).toBe("播放");
    fireEvent.keyDown(input, { key: "Escape" });
    expect(input.value).toBe("");
  });

  it("indexes dynamic API key rows loaded after mount", async () => {
    mockedRequest.mockImplementation((path: string) => {
      if (path === "/api/me/keys") {
        return Promise.resolve({
          keys: [{ slot: 1, present: true, note: "phone", created_at: "2026-12-19T00:00:00Z" }],
        });
      }
      if (path === "/api/me/not-interested") return Promise.resolve({ count: 0 });
      if (path === "/api/emojis") return Promise.resolve({ items: [] });
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      if (path.startsWith("/api/logs")) return Promise.resolve({ logs: [], total: 0 });
      if (path === "/api/me/triggers") return Promise.resolve({ items: [] });
      if (path === "/api/me/sessions") return Promise.resolve({ items: [] });
      return Promise.resolve({});
    });
    renderPage();
    await screen.findByLabelText("第 1 把密钥备注");
    const input = screen.getByLabelText("搜索设置项") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "第 1 把密钥" } });
    const option = screen.getByRole("option", { name: /第 1 把密钥/ });
    expect(option.textContent).toContain("API");
  });

  it("caps a long login-device list and lets the user expand it", async () => {
    const sessions = Array.from({ length: 8 }, (_, i) => ({
      id: `s${i}`,
      user_agent: i === 3 ? "Firefox/120" : "Chrome/120",
      ip: `10.0.0.${i}`,
      created_at: "2026-12-18T00:00:00Z",
      last_seen_at: "2026-12-19T00:00:00Z",
      current: i === 0,
    }));
    mockedRequest.mockImplementation((path: string) => {
      if (path === "/api/me/sessions") return Promise.resolve({ items: sessions });
      if (path === "/api/me/not-interested") return Promise.resolve({ count: 0 });
      if (path === "/api/emojis") return Promise.resolve({ items: [] });
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      if (path === "/api/me/keys") return Promise.resolve({ keys: [] });
      if (path.startsWith("/api/logs")) return Promise.resolve({ logs: [], total: 0 });
      if (path === "/api/me/triggers") return Promise.resolve({ items: [] });
      return Promise.resolve({});
    });
    renderPage();
    await waitFor(() => expect(document.querySelectorAll(".session-item")).toHaveLength(5));
    const expand = screen.getByRole("button", { name: "显示全部 8 台设备" });
    fireEvent.click(expand);
    expect(document.querySelectorAll(".session-item")).toHaveLength(8);
    fireEvent.click(screen.getByRole("button", { name: "收起设备列表" }));
    expect(document.querySelectorAll(".session-item")).toHaveLength(5);
  });

  it("keeps the current login device in the capped list", async () => {
    const sessions = Array.from({ length: 7 }, (_, i) => ({
      id: `s${i}`,
      user_agent: "Chrome/120",
      ip: `10.0.0.${i}`,
      created_at: "2026-12-18T00:00:00Z",
      last_seen_at: "2026-12-19T00:00:00Z",
      current: i === 6,
    }));
    mockedRequest.mockImplementation((path: string) => {
      if (path === "/api/me/sessions") return Promise.resolve({ items: sessions });
      if (path === "/api/me/not-interested") return Promise.resolve({ count: 0 });
      if (path === "/api/emojis") return Promise.resolve({ items: [] });
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      if (path === "/api/me/keys") return Promise.resolve({ keys: [] });
      if (path.startsWith("/api/logs")) return Promise.resolve({ logs: [], total: 0 });
      if (path === "/api/me/triggers") return Promise.resolve({ items: [] });
      return Promise.resolve({});
    });
    renderPage();
    await waitFor(() => expect(document.querySelectorAll(".session-item")).toHaveLength(5));
    expect(document.querySelectorAll(".session-item")[4].textContent).toContain("当前");
  });
});
