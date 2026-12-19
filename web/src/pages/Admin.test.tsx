import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { request } from "../lib/api";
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

    fireEvent.click(screen.getByRole("button", { name: "删除" }));
    fireEvent.click(screen.getByRole("button", { name: "删除" }));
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
