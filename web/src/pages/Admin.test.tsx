import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, request } from "../lib/api";
import Admin from "./Admin";

vi.mock("../lib/session", () => {
  const current = { token: "admin-token", account: { uid: 1, is_admin: true } };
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

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

beforeEach(() => {
  mockedRequest.mockReset();
  vi.spyOn(window, "confirm").mockReturnValue(true);
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("Admin page", () => {
  it("reloads the tab that is active when a mutation finishes", async () => {
    const deleted = deferred<unknown>();
    let deleteCalls = 0;
    const calls: string[] = [];
    mockedRequest.mockImplementation((path: string, opts?: { method?: string }) => {
      calls.push(`${opts?.method ?? "GET"} ${path}`);
      if (path.startsWith("/api/admin/users?")) {
        return Promise.resolve({
          items: [
            {
              uid: 9,
              username: "alice",
              email: null,
              is_admin: false,
              disabled_at: null,
              video_count: 0,
              profile_count: 1,
              created_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 90,
        });
      }
      if (path.startsWith("/api/admin/comments?")) {
        return Promise.resolve({
          items: [
            {
              id: 7,
              video_id: 1,
              video_title: "测试稿件",
              author_uid: 9,
              author_name: "alice",
              content: "待删除评论",
              created_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 1,
        });
      }
      if (path === "/api/admin/comments/7" && opts?.method === "DELETE") {
        deleteCalls += 1;
        return deleted.promise;
      }
      return Promise.resolve({});
    });

    render(
      <MemoryRouter initialEntries={["/admin"]}>
        <Admin />
      </MemoryRouter>,
    );
    expect(await screen.findByText("alice")).toBeTruthy();
    expect(screen.getByText(/共 90 条/)).toBeTruthy();

    fireEvent.click(screen.getByRole("tab", { name: "评论" }));
    expect(await screen.findByText("待删除评论")).toBeTruthy();
    expect(screen.getByText(/共 1 条/)).toBeTruthy();

    const deleteButton = screen.getByRole("button", { name: "删除" }) as HTMLButtonElement;
    fireEvent.click(deleteButton);
    expect(deleteButton.disabled).toBe(true);
    fireEvent.click(deleteButton);
    await waitFor(() => expect(deleteCalls).toBe(1));
    expect(deleteCalls).toBe(1);

    fireEvent.click(screen.getByRole("tab", { name: "用户" }));
    await waitFor(() => expect(screen.getByText(/共 90 条/)).toBeTruthy());

    deleted.resolve(undefined);
    await waitFor(() => {
      const afterDelete = calls.slice(calls.findIndex((call) => call.startsWith("DELETE /api/admin/comments/7")) + 1);
      expect(afterDelete.some((call) => call.startsWith("GET /api/admin/users?"))).toBe(true);
      expect(afterDelete.some((call) => call.startsWith("GET /api/admin/comments?"))).toBe(false);
    });
    expect(screen.getByText(/共 90 条 · 第 1 \/ 3 页/)).toBeTruthy();
  });

  it("shows a table skeleton and retries after an initial load error", async () => {
    const first = deferred<{ items: unknown[]; total: number }>();
    let loads = 0;
    mockedRequest.mockImplementation((path: string) => {
      if (path.startsWith("/api/admin/users?")) {
        loads += 1;
        if (loads === 1) return first.promise;
        return Promise.resolve({
          items: [
            {
              uid: 9,
              username: "alice",
              email: null,
              is_admin: false,
              disabled_at: null,
              video_count: 0,
              profile_count: 1,
              created_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 1,
        });
      }
      return Promise.resolve({});
    });

    render(
      <MemoryRouter initialEntries={["/admin"]}>
        <Admin />
      </MemoryRouter>,
    );
    expect(screen.getByRole("status", { name: "正在读取后台数据" })).toBeTruthy();
    expect(screen.queryByRole("table")).toBeNull();

    first.reject(new ApiError(503, "unavailable", "后台暂不可用"));
    expect(await screen.findByText("没能读取后台数据")).toBeTruthy();
    expect(screen.getByText("后台暂不可用")).toBeTruthy();
    expect(screen.queryByRole("table")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "重试" }));
    expect(await screen.findByText("alice")).toBeTruthy();
    expect(loads).toBe(2);
  });

  it("shows partial and full selection states for users and videos", async () => {
    mockedRequest.mockImplementation((path: string) => {
      if (path.startsWith("/api/admin/users?")) {
        return Promise.resolve({
          items: [
            {
              uid: 1,
              username: "admin",
              email: null,
              is_admin: true,
              disabled_at: null,
              video_count: 0,
              profile_count: 1,
              created_at: "2026-12-19T00:00:00Z",
            },
            {
              uid: 9,
              username: "alice",
              email: null,
              is_admin: false,
              disabled_at: null,
              video_count: 0,
              profile_count: 1,
              created_at: "2026-12-19T00:00:00Z",
            },
            {
              uid: 10,
              username: "bob",
              email: null,
              is_admin: false,
              disabled_at: null,
              video_count: 0,
              profile_count: 1,
              created_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 3,
        });
      }
      if (path.startsWith("/api/admin/videos?")) {
        return Promise.resolve({
          items: [
            {
              id: 1,
              title: "视频甲",
              uploader_uid: 9,
              uploader_name: "alice",
              visibility: "public",
              source_platform: "bilibili",
              views: 10,
              created_at: "2026-12-19T00:00:00Z",
            },
            {
              id: 2,
              title: "视频乙",
              uploader_uid: 10,
              uploader_name: "bob",
              visibility: "private",
              source_platform: null,
              views: 2,
              created_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 2,
        });
      }
      return Promise.resolve({});
    });

    render(
      <MemoryRouter initialEntries={["/admin"]}>
        <Admin />
      </MemoryRouter>,
    );
    expect(await screen.findByText("alice")).toBeTruthy();
    const selectAllUsers = screen.getByLabelText("全选用户") as HTMLInputElement;
    expect(selectAllUsers.indeterminate).toBe(false);
    fireEvent.click(screen.getByLabelText("选择 alice"));
    expect(selectAllUsers.indeterminate).toBe(true);
    expect(selectAllUsers.checked).toBe(false);
    fireEvent.click(screen.getByLabelText("选择 bob"));
    expect(selectAllUsers.indeterminate).toBe(false);
    expect(selectAllUsers.checked).toBe(true);

    fireEvent.click(screen.getByRole("tab", { name: "稿件" }));
    expect(await screen.findByText("视频甲")).toBeTruthy();
    const selectAllVideos = screen.getByLabelText("全选") as HTMLInputElement;
    expect(selectAllVideos.indeterminate).toBe(false);
    fireEvent.click(screen.getByLabelText("选择 视频甲"));
    expect(selectAllVideos.indeterminate).toBe(true);
    expect(selectAllVideos.checked).toBe(false);
    fireEvent.click(screen.getByLabelText("选择 视频乙"));
    expect(selectAllVideos.indeterminate).toBe(false);
    expect(selectAllVideos.checked).toBe(true);
  });

  it("bulk bans selected users without selecting the current admin", async () => {
    let bulkBody: unknown = null;
    let userLoads = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; body?: unknown }) => {
      if (path.startsWith("/api/admin/users?")) {
        userLoads += 1;
        return Promise.resolve({
          items: [
            {
              uid: 1,
              username: "admin",
              email: null,
              is_admin: true,
              disabled_at: null,
              video_count: 0,
              profile_count: 1,
              created_at: "2026-12-19T00:00:00Z",
            },
            {
              uid: 9,
              username: "alice",
              email: null,
              is_admin: false,
              disabled_at: null,
              video_count: 0,
              profile_count: 1,
              created_at: "2026-12-19T00:00:00Z",
            },
            {
              uid: 10,
              username: "bob",
              email: null,
              is_admin: false,
              disabled_at: null,
              video_count: 0,
              profile_count: 1,
              created_at: "2026-12-19T00:00:00Z",
            },
          ],
          total: 3,
        });
      }
      if (path === "/api/admin/users/bulk" && opts?.method === "POST") {
        bulkBody = opts.body;
        return Promise.resolve({ affected: 2 });
      }
      return Promise.resolve({});
    });

    render(
      <MemoryRouter initialEntries={["/admin"]}>
        <Admin />
      </MemoryRouter>,
    );
    expect(await screen.findByText("alice")).toBeTruthy();
    expect((screen.getByLabelText("选择 admin") as HTMLInputElement).disabled).toBe(true);
    fireEvent.click(screen.getByLabelText("全选用户"));
    expect((screen.getByLabelText("选择 alice") as HTMLInputElement).checked).toBe(true);
    expect((screen.getByLabelText("选择 bob") as HTMLInputElement).checked).toBe(true);
    expect((screen.getByLabelText("选择 admin") as HTMLInputElement).checked).toBe(false);

    const bar = document.querySelector(".bulk-bar") as HTMLElement;
    fireEvent.click(within(bar).getByRole("button", { name: "封禁" }));
    await waitFor(() => expect(bulkBody).toEqual({ uids: [9, 10], action: "ban" }));
    await waitFor(() => expect(userLoads).toBe(2));
    expect(screen.getByText("已封禁 2 个账号")).toBeTruthy();
    expect(screen.queryByText(/已选 2 个账号/)).toBeNull();
  });
});
