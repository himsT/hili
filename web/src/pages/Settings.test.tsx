import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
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

  it("shows retryable errors for settings lists instead of empty states", async () => {
    const fails: Record<string, number> = { emojis: 1, triggers: 1, groups: 1, prefs: 1, keys: 1, sessions: 1, logs: 1 };
    const failOnce = (key: string, message: string) => {
      if ((fails[key] ?? 0) > 0) {
        fails[key] -= 1;
        return Promise.reject(new ApiError(503, "unavailable", message));
      }
      return null;
    };
    mockedRequest.mockImplementation((path: string) => {
      if (path === "/api/emojis") {
        return failOnce("emojis", "表情离线") ?? Promise.resolve({
          items: [{ id: 1, name: "wave", url: "https://cdn.example/wave.png", is_public: true, is_mine: true, owner_uid: 1 }],
        });
      }
      if (path === "/api/me/triggers") {
        return failOnce("triggers", "规则离线") ?? Promise.resolve({
          items: [{ id: 1, name: "规则一", condition: 'action == "like"', action: "log", action_config: {}, enabled: true, video_id: null, last_fired: null, created_at: "2026-12-19T00:00:00Z" }],
        });
      }
      if (path.startsWith("/api/me/groups")) {
        return failOnce("groups", "分组离线") ?? Promise.resolve({
          items: [{ id: 1, name: "稍后看", group_type: "favorite", count: 2, created_at: "2026-12-19T00:00:00Z" }],
        });
      }
      if (path === "/api/me/not-interested") {
        return failOnce("prefs", "偏好离线") ?? Promise.resolve({ count: 3 });
      }
      if (path === "/api/me/keys") {
        return failOnce("keys", "密钥离线") ?? Promise.resolve({
          keys: [{ slot: 1, present: true, note: "phone", created_at: "2026-12-19T00:00:00Z" }],
        });
      }
      if (path === "/api/me/sessions") {
        return failOnce("sessions", "设备离线") ?? Promise.resolve({
          items: [{ id: "s1", user_agent: "Chrome/120", ip: "10.0.0.1", created_at: "2026-12-18T00:00:00Z", last_seen_at: "2026-12-19T00:00:00Z", current: true }],
        });
      }
      if (path.startsWith("/api/logs")) {
        return failOnce("logs", "日志离线") ?? Promise.resolve({
          logs: [{ id: 1, action: "account.login", target_type: "account", target_id: 1, detail: {}, ip_address: "10.0.0.1", created_at: "2026-12-19T00:00:00Z" }],
          total: 1,
        });
      }
      return Promise.resolve({});
    });

    renderPage();
    for (const message of ["表情离线", "规则离线", "分组离线", "密钥离线", "设备离线", "日志离线"]) {
      expect(await screen.findByText(message)).toBeTruthy();
    }
    expect(screen.getAllByText("暂时读不到").length).toBeGreaterThanOrEqual(2);
    expect(screen.queryByText("还没有分组。")).toBeNull();
    expect(screen.queryByText("还没有规则。")).toBeNull();

    const clickInlineRetry = (root: Element) => {
      const button = root.querySelector<HTMLButtonElement>(".inline-error button");
      expect(button).toBeTruthy();
      fireEvent.click(button!);
    };

    clickInlineRetry(document.querySelector("#emoji")!);
    expect(await screen.findByText(":wave:")).toBeTruthy();
    clickInlineRetry(document.querySelector("#triggers")!);
    expect(await screen.findByText("规则一")).toBeTruthy();
    clickInlineRetry(document.querySelector("#groups")!);
    expect(await screen.findByText("稍后看")).toBeTruthy();
    fireEvent.click(within(document.querySelector("#privacy")!).getByRole("button", { name: /重试/ }));
    await waitFor(() => expect(screen.getByText("3 条")).toBeTruthy());
    clickInlineRetry(document.querySelector("#api")!);
    expect(await screen.findByLabelText("第 1 把密钥备注")).toBeTruthy();
    clickInlineRetry(document.querySelector("#account")!);
    await waitFor(() => expect(document.querySelectorAll(".session-item")).toHaveLength(1));
    clickInlineRetry(document.querySelector("#logs")!);
    await waitFor(() => expect(document.querySelector("#logs .log-table td.action")?.textContent).toBe("登录"));
    for (const message of ["表情离线", "规则离线", "分组离线", "密钥离线", "设备离线", "日志离线"]) {
      expect(screen.queryByText(message)).toBeNull();
    }
  });

  it("manages fan groups alongside favorite and follow groups", async () => {
    let fanLoads = 0;
    const posts: unknown[] = [];
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/me/groups" && opts?.method === "POST") {
        posts.push(opts.body);
        return Promise.resolve({ group: { id: 10, group_type: "fan", name: "新粉丝组", count: 0 } });
      }
      if (path === "/api/me/groups?type=fan") {
        fanLoads += 1;
        return Promise.resolve({
          items:
            fanLoads === 1
              ? [{ id: 9, group_type: "fan", name: "活跃粉丝", count: 1 }]
              : [
                  { id: 9, group_type: "fan", name: "活跃粉丝", count: 1 },
                  { id: 10, group_type: "fan", name: "新粉丝组", count: 0 },
                ],
        });
      }
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      if (path === "/api/me/keys") return Promise.resolve({ keys: [] });
      if (path === "/api/me/sessions") return Promise.resolve({ items: [] });
      if (path === "/api/me/triggers") return Promise.resolve({ items: [] });
      if (path === "/api/emojis") return Promise.resolve({ items: [] });
      if (path === "/api/me/not-interested") return Promise.resolve({ count: 0 });
      if (path.startsWith("/api/logs")) return Promise.resolve({ logs: [], total: 0 });
      return Promise.resolve({});
    });
    renderPage();
    fireEvent.click(await screen.findByRole("tab", { name: "粉丝分组" }));
    expect(await screen.findByText("活跃粉丝")).toBeTruthy();
    const section = document.querySelector("#groups") as HTMLElement;
    fireEvent.change(within(section).getByLabelText("分组名"), { target: { value: "新粉丝组" } });
    fireEvent.click(within(section).getByRole("button", { name: "新建" }));
    await waitFor(() => expect(posts).toEqual([{ group_type: "fan", name: "新粉丝组" }]));
    expect(await within(section).findByText("新粉丝组")).toBeTruthy();
  });

  it("ignores a delayed triggers failure from the previous account", async () => {
    const oldTriggers = deferred<{ items: unknown[] }>();
    let oldCalls = 0;
    mockedRequest.mockImplementation((path: string, opts?: { token?: string }) => {
      if (path === "/api/me/triggers") {
        if (opts?.token === "token-a") {
          oldCalls += 1;
          return oldTriggers.promise;
        }
        return Promise.resolve({
          items: [{ id: 2, name: "新账号规则", condition: "true", action: "log", action_config: {}, enabled: true, video_id: null, last_fired: null, created_at: "2026-12-19T00:00:00Z" }],
        });
      }
      if (path === "/api/me/not-interested") return Promise.resolve({ count: 0 });
      if (path === "/api/emojis") return Promise.resolve({ items: [] });
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      if (path === "/api/me/keys") return Promise.resolve({ keys: [] });
      if (path.startsWith("/api/logs")) return Promise.resolve({ logs: [], total: 0 });
      if (path === "/api/me/sessions") return Promise.resolve({ items: [] });
      return Promise.resolve({});
    });
    const view = renderPage();
    await waitFor(() => expect(oldCalls).toBe(1));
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
    expect(await screen.findByText("新账号规则")).toBeTruthy();
    oldTriggers.reject(new ApiError(503, "unavailable", "旧账号规则读取失败"));
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.queryByText("旧账号规则读取失败")).toBeNull();
    expect(screen.getByText("新账号规则")).toBeTruthy();
  });

  it("marks unsaved inline settings, restores drafts and warns before unload", () => {
    session.current = {
      token: "token-a",
      account: {
        uid: 1,
        username: "alice",
        email: "alice@example.com",
        location_city: "杭州",
        avatar_url: "",
        bio: "旧简介",
        space_settings: { upper_bg: "#eef3f8", lower_bg: "#fafcff", overall_bg: "", custom_css: "" },
        global_settings: {
          blacklist_users: ["spam"],
          blacklist_keywords: ["剧透"],
          blacklist_domains: [],
          danmaku_block_words: ["广告"],
        },
      },
      profiles: [],
      default_profile_id: "p1",
    };
    renderPage();
    expect(screen.queryAllByText("未保存")).toHaveLength(0);
    const spaceSave = screen.getByRole("button", { name: "保存空间" }) as HTMLButtonElement;
    expect(spaceSave.disabled).toBe(true);

    const nameInput = screen.getByLabelText("账号名") as HTMLInputElement;
    const nameForm = nameInput.closest("form") as HTMLFormElement;
    const nameSave = within(nameForm).getByRole("button", { name: "保存" }) as HTMLButtonElement;
    expect(nameSave.disabled).toBe(true);
    fireEvent.change(nameInput, { target: { value: "alice2" } });
    expect(document.querySelectorAll("#account .tag-dirty")).toHaveLength(1);
    expect(nameSave.disabled).toBe(false);
    const before = new Event("beforeunload", { cancelable: true });
    expect(window.dispatchEvent(before)).toBe(false);
    expect(before.defaultPrevented).toBe(true);
    fireEvent.click(within(nameForm).getByRole("button", { name: "还原" }));
    expect(nameInput.value).toBe("alice");
    expect(nameSave.disabled).toBe(true);
    expect(screen.queryAllByText("未保存")).toHaveLength(0);
    const restored = new Event("beforeunload", { cancelable: true });
    expect(window.dispatchEvent(restored)).toBe(true);
    expect(restored.defaultPrevented).toBe(false);

    const bioInput = screen.getByLabelText("空间简介") as HTMLTextAreaElement;
    fireEvent.change(bioInput, { target: { value: "新简介" } });
    expect(spaceSave.disabled).toBe(false);
    expect(document.querySelectorAll("#space .tag-dirty")).toHaveLength(1);
    fireEvent.click(within(document.querySelector("#space form")!).getByRole("button", { name: "还原" }));
    expect(bioInput.value).toBe("旧简介");
    expect(spaceSave.disabled).toBe(true);

    const emailInput = screen.getByLabelText("邮箱") as HTMLInputElement;
    const emailForm = emailInput.closest("form") as HTMLFormElement;
    fireEvent.change(emailInput, { target: { value: "new@example.com" } });
    expect(document.querySelectorAll("#account .tag-dirty")).toHaveLength(1);
    expect(within(emailForm).getByRole("button", { name: "保存邮箱" }).hasAttribute("disabled")).toBe(true);
    fireEvent.click(within(emailForm).getByRole("button", { name: "还原" }));
    expect(emailInput.value).toBe("alice@example.com");

    const locationInput = screen.getByLabelText("位置") as HTMLInputElement;
    const locationForm = locationInput.closest("form") as HTMLFormElement;
    fireEvent.change(locationInput, { target: { value: "上海" } });
    expect(within(locationForm).getByRole("button", { name: "保存" }).hasAttribute("disabled")).toBe(false);
    fireEvent.click(within(locationForm).getByRole("button", { name: "还原" }));
    expect(locationInput.value).toBe("杭州");

    const blocked = screen.getByLabelText("屏蔽用户") as HTMLTextAreaElement;
    const blacklistSave = screen.getByRole("button", { name: "保存黑名单" }) as HTMLButtonElement;
    expect(blacklistSave.disabled).toBe(true);
    fireEvent.change(blocked, { target: { value: "spam\nabuse" } });
    expect(blacklistSave.disabled).toBe(false);
    expect(document.querySelectorAll("#privacy .tag-dirty")).toHaveLength(1);
    fireEvent.click(within(document.querySelector("#privacy")!).getByRole("button", { name: "还原" }));
    expect(blocked.value).toBe("spam");
    expect(blacklistSave.disabled).toBe(true);

    const words = screen.getByLabelText("弹幕屏蔽词") as HTMLTextAreaElement;
    const wordsForm = words.closest("form") as HTMLFormElement;
    const wordsSave = within(wordsForm).getByRole("button", { name: "保存屏蔽词" }) as HTMLButtonElement;
    expect(wordsSave.disabled).toBe(true);
    fireEvent.change(words, { target: { value: "广告\n引战" } });
    expect(wordsSave.disabled).toBe(false);
    fireEvent.click(within(wordsForm).getByRole("button", { name: "还原" }));
    expect(words.value).toBe("广告");
    expect(wordsSave.disabled).toBe(true);
    expect(screen.queryAllByText("未保存")).toHaveLength(0);
  });

  it("clears inline setting drafts after switching accounts", async () => {
    session.current = {
      token: "token-a",
      account: {
        uid: 1,
        username: "alice",
        email: "alice@example.com",
        location_city: "杭州",
        avatar_url: "",
        bio: "旧简介",
        space_settings: {},
        global_settings: {},
      },
      profiles: [],
      default_profile_id: "p1",
    };
    const view = renderPage();
    fireEvent.change(screen.getByLabelText("账号名"), { target: { value: "alice2" } });
    fireEvent.change(screen.getByLabelText("空间简介"), { target: { value: "草稿" } });
    expect(screen.getAllByText("未保存").length).toBeGreaterThan(0);

    session.current = {
      token: "token-b",
      account: {
        uid: 2,
        username: "bob",
        email: null,
        location_city: null,
        avatar_url: null,
        bio: null,
        space_settings: {},
        global_settings: {},
      },
      profiles: [],
      default_profile_id: "p2",
    };
    view.rerender(
      <MemoryRouter initialEntries={["/settings"]}>
        <Settings />
      </MemoryRouter>,
    );
    await waitFor(() => expect((screen.getByLabelText("账号名") as HTMLInputElement).value).toBe("bob"));
    expect((screen.getByLabelText("空间简介") as HTMLTextAreaElement).value).toBe("");
    expect(screen.queryAllByText("未保存")).toHaveLength(0);
  });

  it("validates custom space CSS before saving", () => {
    renderPage();
    const css = screen.getByLabelText("空间自定义 CSS") as HTMLTextAreaElement;
    const save = screen.getByRole("button", { name: "保存空间" }) as HTMLButtonElement;
    expect(save.disabled).toBe(true);
    fireEvent.change(css, { target: { value: "@import url('x.css');" } });
    expect(screen.getByText(/不能引用外部样式表/)).toBeTruthy();
    expect(css.getAttribute("aria-invalid")).toBe("true");
    expect(save.disabled).toBe(true);
    fireEvent.change(css, { target: { value: ".name { font-weight: 700; }" } });
    expect(screen.queryByText(/不能引用外部样式表/)).toBeNull();
    expect(save.disabled).toBe(false);
  });
});
