import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, request } from "../lib/api";
import Space from "./Space";

vi.mock("../lib/session", () => {
  const current = {
    token: "token",
    account: { uid: 1, username: "preview", global_settings: {} },
  };
  return {
    useSession: () => ({
      current,
      profileId: "profile-1",
      site: null,
      setAccount: vi.fn(),
    }),
  };
});

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    request: vi.fn((path: string) => {
      if (path === "/api/users/1") {
        return Promise.resolve({
          user: {
            uid: 1,
            username: "preview",
            avatar_url: null,
            bio: "原简介",
            space_settings: { upper_bg: "#eef1f2", lower_bg: "#ffffff", overall_bg: "", custom_css: "" },
            location_city: null,
            ip_location: null,
            created_at: "2026-12-19T00:00:00Z",
          },
          videos: [],
          video_count: 0,
          followers: 0,
          following: 0,
          is_following: false,
          has_custom_space: false,
        });
      }
      if (path.startsWith("/api/me/groups")) {
        return Promise.resolve({
          items:
            path.includes("type=fan")
              ? [{ id: 9, group_type: "fan", name: "活跃粉丝", count: 1 }]
              : [],
        });
      }
      if (path === "/api/me/follow-groups" || path === "/api/me/fan-groups") {
        return Promise.resolve({ items: [] });
      }
      if (path.startsWith("/api/users/1/followers")) {
        return Promise.resolve({
          items: [
            {
              uid: 2,
              username: "fan",
              avatar_url: null,
              bio: "fan 的简介",
              is_following: false,
              followed_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 1,
        });
      }
      return Promise.resolve({});
    }),
  };
});

const mockedRequest = vi.mocked(request);

afterEach(() => {
  cleanup();
  mockedRequest.mockClear();
});

describe("Space editor", () => {
  it("applies themes, switches preview device and restores unsaved edits", async () => {
    render(
      <MemoryRouter initialEntries={["/u/1"]}>
        <Routes>
          <Route path="/u/:uid" element={<Space />} />
        </Routes>
      </MemoryRouter>,
    );

    const editButton = await screen.findByRole("button", { name: /编辑空间/ });
    fireEvent.click(editButton);
    expect(await screen.findByRole("button", { name: "晨雾主题：清透蓝灰" })).toBeTruthy();
    const preview = document.querySelector(".space-preview") as HTMLElement;
    const status = document.querySelector(".space-editor-status") as HTMLElement;
    const reset = screen.getByRole("button", { name: /还原/ }) as HTMLButtonElement;
    expect(status.getAttribute("data-dirty")).toBe("false");
    expect(reset.disabled).toBe(true);

    const mist = screen.getByRole("button", { name: "晨雾主题：清透蓝灰" });
    fireEvent.click(mist);
    expect(mist.getAttribute("aria-pressed")).toBe("true");
    expect(status.getAttribute("data-dirty")).toBe("true");
    expect(reset.disabled).toBe(false);

    fireEvent.click(screen.getByRole("button", { name: "手机" }));
    expect(preview.getAttribute("data-device")).toBe("mobile");
    fireEvent.click(screen.getByRole("button", { name: "青瓷主题：整幅浅绿" }));
    expect(screen.getByRole("button", { name: "青瓷主题：整幅浅绿" }).getAttribute("aria-pressed")).toBe("true");

    const bio = screen.getByLabelText("简介") as HTMLTextAreaElement;
    fireEvent.change(bio, { target: { value: "临时简介" } });
    expect(status.getAttribute("data-dirty")).toBe("true");
    fireEvent.click(reset);
    expect(bio.value).toBe("原简介");
    expect(status.getAttribute("data-dirty")).toBe("false");
    expect(reset.disabled).toBe(true);
    expect(screen.getByRole("button", { name: "晨雾主题：清透蓝灰" }).getAttribute("aria-pressed")).toBe("false");
  });

  it("asks before closing an editor with unsaved changes", async () => {
    const confirm = vi.spyOn(window, "confirm");
    render(
      <MemoryRouter initialEntries={["/u/1"]}>
        <Routes>
          <Route path="/u/:uid" element={<Space />} />
        </Routes>
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole("button", { name: /编辑空间/ }));
    const bio = (await screen.findByLabelText("简介")) as HTMLTextAreaElement;
    fireEvent.change(bio, { target: { value: "未保存简介" } });
    confirm.mockReturnValueOnce(false);
    fireEvent.click(screen.getByRole("button", { name: "取消" }));
    expect(confirm).toHaveBeenCalledTimes(1);
    expect(document.querySelector(".modal")).toBeTruthy();
    confirm.mockReturnValueOnce(true);
    fireEvent.click(screen.getByRole("button", { name: "取消" }));
    expect(confirm).toHaveBeenCalledTimes(2);
    expect(document.querySelector(".modal")).toBeNull();
    confirm.mockRestore();
  });
});

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

describe("Space action feedback", () => {
  it("shows a toast when following fails", async () => {
    const original = mockedRequest.getMockImplementation();
    mockedRequest.mockImplementation((path: string, opts?: { method?: string }) => {
      if (path === "/api/users/2") {
        return Promise.resolve({
          user: {
            uid: 2,
            username: "bob",
            avatar_url: null,
            bio: "bob 的简介",
            space_settings: {},
            location_city: null,
            ip_location: null,
            created_at: "2026-12-19T00:00:00Z",
          },
          videos: [],
          video_count: 0,
          followers: 0,
          following: 0,
          is_following: false,
          has_custom_space: false,
        });
      }
      if (path === "/api/users/2/follow" && opts?.method === "POST") {
        return Promise.reject(new ApiError(503, "unavailable", "暂时不能关注"));
      }
      if (path.startsWith("/api/me/groups")) {
        return Promise.resolve({
          items:
            path.includes("type=fan")
              ? [{ id: 9, group_type: "fan", name: "活跃粉丝", count: 1 }]
              : [],
        });
      }
      if (path === "/api/me/follow-groups" || path === "/api/me/fan-groups") {
        return Promise.resolve({ items: [] });
      }
      if (path.startsWith("/api/users/1/followers")) {
        return Promise.resolve({
          items: [
            {
              uid: 2,
              username: "fan",
              avatar_url: null,
              bio: "fan 的简介",
              is_following: false,
              followed_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 1,
        });
      }
      return Promise.resolve({});
    });
    try {
      render(
        <MemoryRouter initialEntries={["/u/2"]}>
          <Routes>
            <Route path="/u/:uid" element={<Space />} />
          </Routes>
        </MemoryRouter>,
      );
      const follow = await screen.findByRole("button", { name: "关注" });
      fireEvent.click(follow);
      expect(await screen.findByText("暂时不能关注")).toBeTruthy();
    } finally {
      if (original) mockedRequest.mockImplementation(original);
    }
  });

  it("sends at most one follow request for two synchronous clicks", async () => {
    const original = mockedRequest.getMockImplementation();
    const pending = deferred<{ following: boolean; followers: number }>();
    let calls = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string }) => {
      if (path === "/api/users/2") {
        return Promise.resolve({
          user: {
            uid: 2,
            username: "bob",
            avatar_url: null,
            bio: "bob 的简介",
            space_settings: {},
            location_city: null,
            ip_location: null,
            created_at: "2026-12-19T00:00:00Z",
          },
          videos: [],
          video_count: 0,
          followers: 0,
          following: 0,
          is_following: false,
          has_custom_space: false,
        });
      }
      if (path === "/api/users/2/follow" && opts?.method === "POST") {
        calls += 1;
        return pending.promise;
      }
      if (path.startsWith("/api/me/groups")) {
        return Promise.resolve({
          items:
            path.includes("type=fan")
              ? [{ id: 9, group_type: "fan", name: "活跃粉丝", count: 1 }]
              : [],
        });
      }
      if (path === "/api/me/follow-groups" || path === "/api/me/fan-groups") {
        return Promise.resolve({ items: [] });
      }
      if (path.startsWith("/api/users/1/followers")) {
        return Promise.resolve({
          items: [
            {
              uid: 2,
              username: "fan",
              avatar_url: null,
              bio: "fan 的简介",
              is_following: false,
              followed_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 1,
        });
      }
      return Promise.resolve({});
    });
    try {
      render(
        <MemoryRouter initialEntries={["/u/2"]}>
          <Routes>
            <Route path="/u/:uid" element={<Space />} />
          </Routes>
        </MemoryRouter>,
      );
      const follow = (await screen.findByRole("button", { name: "关注" })) as HTMLButtonElement;
      await act(async () => {
        follow.click();
        follow.click();
      });
      expect(calls).toBe(1);
      await act(async () => {
        pending.resolve({ following: true, followers: 1 });
      });
      expect(await screen.findByRole("button", { name: "已关注" })).toBeTruthy();
    } finally {
      if (original) mockedRequest.mockImplementation(original);
    }
  });

  it("validates background format and syncs the hex color picker", async () => {
    render(
      <MemoryRouter initialEntries={["/u/1"]}>
        <Routes>
          <Route path="/u/:uid" element={<Space />} />
        </Routes>
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole("button", { name: /编辑空间/ }));
    const overall = (await screen.findByLabelText("整体背景")) as HTMLInputElement;
    fireEvent.change(overall, { target: { value: "not a color" } });
    expect(screen.getByText(/格式不支持/)).toBeTruthy();
    expect(overall.getAttribute("aria-invalid")).toBe("true");
    expect(document.querySelector('.bg-field[data-invalid="true"]')).toBeTruthy();
    expect((screen.getByRole("button", { name: "保存空间" }) as HTMLButtonElement).disabled).toBe(true);

    const picker = screen.getByLabelText("整体背景取色") as HTMLInputElement;
    expect(picker.value).toBe("#ffffff");
    fireEvent.change(overall, { target: { value: "#abc" } });
    expect(picker.value).toBe("#aabbcc");
    expect(screen.queryByText(/格式不支持/)).toBeNull();
    expect((screen.getByRole("button", { name: "保存空间" }) as HTMLButtonElement).disabled).toBe(false);
    fireEvent.change(picker, { target: { value: "#123456" } });
    expect(overall.value).toBe("#123456");

    fireEvent.change(overall, { target: { value: "https://example.test/bg.jpg" } });
    expect(screen.queryByLabelText("整体背景取色")).toBeNull();
  });
});


describe("Space loading and error states", () => {
  const bobSpace = {
    user: {
      uid: 3,
      username: "bob",
      avatar_url: null,
      bio: "bob 的简介",
      space_settings: {},
      location_city: null,
      ip_location: null,
      created_at: "2026-12-19T00:00:00Z",
    },
    videos: [],
    video_count: 0,
    followers: 0,
    following: 0,
    is_following: false,
    has_custom_space: false,
  };

  it("shows a space skeleton and retries after a load failure", async () => {
    const original = mockedRequest.getMockImplementation();
    const pending = deferred<typeof bobSpace>();
    let loads = 0;
    mockedRequest.mockImplementation((path: string) => {
      if (path === "/api/users/3") {
        loads += 1;
        if (loads === 1) return pending.promise;
        return Promise.resolve(bobSpace);
      }
      if (path.startsWith("/api/me/groups")) {
        return Promise.resolve({
          items:
            path.includes("type=fan")
              ? [{ id: 9, group_type: "fan", name: "活跃粉丝", count: 1 }]
              : [],
        });
      }
      if (path === "/api/me/follow-groups" || path === "/api/me/fan-groups") {
        return Promise.resolve({ items: [] });
      }
      if (path.startsWith("/api/users/1/followers")) {
        return Promise.resolve({
          items: [
            {
              uid: 2,
              username: "fan",
              avatar_url: null,
              bio: "fan 的简介",
              is_following: false,
              followed_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 1,
        });
      }
      return Promise.resolve({});
    });
    try {
      render(
        <MemoryRouter initialEntries={["/u/3"]}>
          <Routes>
            <Route path="/u/:uid" element={<Space />} />
          </Routes>
        </MemoryRouter>,
      );
      expect(screen.getByRole("status", { name: "正在读取空间" })).toBeTruthy();
      pending.reject(new ApiError(503, "unavailable", "空间服务暂不可用"));
      expect(await screen.findByText("没能读取空间")).toBeTruthy();
      expect(screen.getByText("空间服务暂不可用")).toBeTruthy();

      fireEvent.click(screen.getByRole("button", { name: "重试" }));
      expect(await screen.findByRole("heading", { level: 1, name: "bob" })).toBeTruthy();
      expect(loads).toBe(2);
    } finally {
      if (original) mockedRequest.mockImplementation(original);
    }
  });

  it("does not offer retry when the space does not exist", async () => {
    const original = mockedRequest.getMockImplementation();
    mockedRequest.mockImplementation((path: string) => {
      if (path === "/api/users/404") {
        return Promise.reject(new ApiError(404, "not_found", "用户不存在"));
      }
      if (path.startsWith("/api/me/groups")) {
        return Promise.resolve({
          items:
            path.includes("type=fan")
              ? [{ id: 9, group_type: "fan", name: "活跃粉丝", count: 1 }]
              : [],
        });
      }
      if (path === "/api/me/follow-groups" || path === "/api/me/fan-groups") {
        return Promise.resolve({ items: [] });
      }
      if (path.startsWith("/api/users/1/followers")) {
        return Promise.resolve({
          items: [
            {
              uid: 2,
              username: "fan",
              avatar_url: null,
              bio: "fan 的简介",
              is_following: false,
              followed_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 1,
        });
      }
      return Promise.resolve({});
    });
    try {
      render(
        <MemoryRouter initialEntries={["/u/404"]}>
          <Routes>
            <Route path="/u/:uid" element={<Space />} />
          </Routes>
        </MemoryRouter>,
      );
      expect(await screen.findByText("没能读取空间")).toBeTruthy();
      expect(screen.getByText("用户不存在")).toBeTruthy();
      expect(screen.queryByRole("button", { name: "重试" })).toBeNull();
      expect(screen.getByRole("link", { name: "回首页" })).toBeTruthy();
    } finally {
      if (original) mockedRequest.mockImplementation(original);
    }
  });

  it("previews draft custom CSS in a sandboxed iframe and validates CSS", async () => {
    render(
      <MemoryRouter initialEntries={["/u/1"]}>
        <Routes>
          <Route path="/u/:uid" element={<Space />} />
        </Routes>
      </MemoryRouter>,
    );
    fireEvent.click(await screen.findByRole("button", { name: /编辑空间/ }));
    const css = (await screen.findByLabelText("样式代码")) as HTMLTextAreaElement;
    fireEvent.change(css, { target: { value: ".name { color: #cf3035; }" } });
    fireEvent.click(screen.getByRole("button", { name: "自定义 CSS" }));
    await waitFor(() => expect(document.querySelector(".space-preview-iframe")).toBeTruthy());
    const frame = document.querySelector(".space-preview-iframe") as HTMLIFrameElement;
    expect(frame.getAttribute("sandbox")).toBe("");
    expect(frame.getAttribute("title")).toBe("自定义 CSS 预览");
    expect(frame.getAttribute("srcdoc")).toContain(".name { color: #cf3035; }");
    expect(frame.getAttribute("srcdoc")).toContain("Content-Security-Policy");

    const bio = screen.getByLabelText("简介") as HTMLTextAreaElement;
    fireEvent.change(bio, { target: { value: "<b>草稿</b>" } });
    await waitFor(() =>
      expect(
        (document.querySelector(".space-preview-iframe") as HTMLIFrameElement)?.getAttribute("srcdoc"),
      ).toContain("&lt;b&gt;草稿&lt;/b&gt;"),
    );

    fireEvent.change(css, { target: { value: "@import url('x.css');" } });
    expect((await screen.findAllByText(/不能引用外部样式表/)).length).toBeGreaterThanOrEqual(1);
    expect(css.getAttribute("aria-invalid")).toBe("true");
    expect(document.querySelector(".space-preview-iframe")).toBeNull();
    expect((screen.getByRole("button", { name: "保存空间" }) as HTMLButtonElement).disabled).toBe(true);

    fireEvent.change(css, { target: { value: ".name { font-weight: 800; }" } });
    await waitFor(() =>
      expect(
        (document.querySelector(".space-preview-iframe") as HTMLIFrameElement)?.getAttribute("srcdoc"),
      ).toContain(".name { font-weight: 800; }"),
    );

    fireEvent.change(screen.getByLabelText("上部背景"), { target: { value: "not-a-color" } });
    await waitFor(() => expect(document.querySelector(".space-preview-iframe")).toBeNull());
    expect(screen.getAllByText(/背景格式不支持/).length).toBeGreaterThanOrEqual(1);
    expect((screen.getByRole("button", { name: "保存空间" }) as HTMLButtonElement).disabled).toBe(true);
  });
});

describe("Space fan groups", () => {
  it("assigns a follower to a fan group from the owner's followers tab", async () => {
    const calls: { method?: string; body?: unknown }[] = [];
    const original = mockedRequest.getMockImplementation();
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path === "/api/users/1") {
        return Promise.resolve({
          user: {
            uid: 1,
            username: "preview",
            avatar_url: null,
            bio: "原简介",
            space_settings: {},
            location_city: null,
            ip_location: null,
            created_at: "2026-12-19T00:00:00Z",
          },
          videos: [],
          video_count: 0,
          followers: 1,
          following: 0,
          is_following: false,
          has_custom_space: false,
        });
      }
      if (path === "/api/me/groups?type=fan") {
        return Promise.resolve({ items: [{ id: 9, group_type: "fan", name: "活跃粉丝", count: 1 }] });
      }
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      if (path === "/api/me/fan-groups" || path === "/api/me/follow-groups") {
        return Promise.resolve({ items: [] });
      }
      if (path.startsWith("/api/users/1/followers")) {
        return Promise.resolve({
          items: [
            {
              uid: 2,
              username: "fan",
              avatar_url: null,
              bio: "",
              is_following: false,
              followed_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 1,
        });
      }
      if (path === "/api/me/fans/2/group" && opts?.method === "POST") {
        calls.push({ method: opts.method, body: opts.body });
        return Promise.resolve({});
      }
      return Promise.resolve({});
    });
    try {
      render(
        <MemoryRouter initialEntries={["/u/1"]}>
          <Routes>
            <Route path="/u/:uid" element={<Space />} />
          </Routes>
        </MemoryRouter>,
      );
      const followers = await screen.findByRole("tab", { name: /粉丝/ });
      fireEvent.click(followers);
      const select = (await screen.findByLabelText("fan 的粉丝分组")) as HTMLSelectElement;
      fireEvent.change(select, { target: { value: "9" } });
      await waitFor(() => expect(calls).toEqual([{ method: "POST", body: { group_id: 9 } }]));
      await waitFor(() => expect(select.value).toBe("9"));
    } finally {
      if (original) mockedRequest.mockImplementation(original);
    }
  });
});
