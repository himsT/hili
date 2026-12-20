import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError, request, type AppNotification } from "../lib/api";
import Notifications from "./Notifications";

const session = vi.hoisted(() => ({
  current: {
    token: "token-a",
    account: { uid: 1, username: "alice" },
  } as Record<string, unknown>,
  profileId: "profile-a",
}));

vi.mock("../lib/session", () => ({
  useSession: () => ({
    current: session.current,
    profileId: session.profileId,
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

function notification(id: number, actor: string, read = false): AppNotification {
  return {
    id,
    kind: "follow",
    read,
    created_at: "2026-12-19T00:00:00Z",
    comment_id: null,
    actor: { uid: id + 10, username: actor, avatar_url: null },
    video: null,
  };
}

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
  session.current = { token: "token-a", account: { uid: 1, username: "alice" } };
  session.profileId = "profile-a";
  mockedRequest.mockReset();
});

afterEach(cleanup);

function LocationProbe() {
  const location = useLocation();
  return <div data-testid="location">{location.pathname}</div>;
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/notifications"]}>
      <LocationProbe />
      <Routes>
        <Route path="/notifications" element={<Notifications />} />
        <Route path="/u/:uid" element={<div>space page</div>} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("Notifications page", () => {
  it("does not mark the new account read when an old read-all request finishes", async () => {
    const readAll = deferred<unknown>();
    let readAllToken = "";
    let readAllCalls = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; token?: string }) => {
      if (path.startsWith("/api/notifications?") && opts?.token === "token-a") {
        return Promise.resolve({ items: [notification(1, "bob")], unread: 1, total: 1 });
      }
      if (path.startsWith("/api/notifications?") && opts?.token === "token-b") {
        return Promise.resolve({ items: [notification(2, "dave")], unread: 1, total: 1 });
      }
      if (path === "/api/notifications/read-all" && opts?.method === "POST") {
        readAllCalls += 1;
        readAllToken = opts.token ?? "";
        return readAll.promise;
      }
      return Promise.resolve({});
    });

    const view = renderPage();
    expect(await screen.findByText("bob")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /全部已读/ }));
    fireEvent.click(screen.getByRole("button", { name: /处理中|全部已读/ }));
    await waitFor(() => expect(readAllToken).toBe("token-a"));
    expect(readAllCalls).toBe(1);

    session.current = { token: "token-b", account: { uid: 2, username: "dave" } };
    session.profileId = "profile-b";
    view.rerender(
      <MemoryRouter initialEntries={["/notifications"]}>
        <LocationProbe />
        <Routes>
          <Route path="/notifications" element={<Notifications />} />
          <Route path="/u/:uid" element={<div>space page</div>} />
        </Routes>
      </MemoryRouter>,
    );
    expect(await screen.findByText("dave")).toBeTruthy();
    expect(screen.getByText("1 条未读")).toBeTruthy();

    readAll.resolve(undefined);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.getByText("1 条未读")).toBeTruthy();
    expect(screen.getByRole("button", { name: /dave/ }).getAttribute("data-unread")).toBe("true");
  });

  it("loads more notifications once when the button is double clicked", async () => {
    const second = deferred<{ items: AppNotification[]; unread: number; total: number }>();
    let page2Calls = 0;
    mockedRequest.mockImplementation((path: string) => {
      if (path.includes("page=2")) {
        page2Calls += 1;
        return second.promise;
      }
      if (path.startsWith("/api/notifications?")) {
        return Promise.resolve({ items: [notification(1, "bob")], unread: 1, total: 30 });
      }
      return Promise.resolve({});
    });

    renderPage();
    expect(await screen.findByText("bob")).toBeTruthy();
    const button = screen.getByRole("button", { name: "加载更多" });
    fireEvent.click(button);
    fireEvent.click(button);
    await waitFor(() => expect(page2Calls).toBe(1));
    second.resolve({ items: [notification(2, "dave")], unread: 1, total: 30 });
    expect(await screen.findByText("dave")).toBeTruthy();
    expect(page2Calls).toBe(1);
  });

  it("filters unread notifications through the API", async () => {
    let unreadRequests = 0;
    mockedRequest.mockImplementation((path: string) => {
      if (path.includes("unread=1")) {
        unreadRequests += 1;
        return Promise.resolve({ items: [notification(2, "dave")], unread: 1, total: 1 });
      }
      if (path.startsWith("/api/notifications?")) {
        return Promise.resolve({
          items: [notification(1, "bob", true), notification(2, "dave")],
          unread: 1,
          total: 2,
        });
      }
      return Promise.resolve({});
    });

    renderPage();
    expect(await screen.findByText("bob")).toBeTruthy();
    fireEvent.click(screen.getByRole("tab", { name: "未读" }));
    expect(await screen.findByText("dave")).toBeTruthy();
    await waitFor(() => expect(unreadRequests).toBe(1));
    expect(screen.queryByText("bob")).toBeNull();
    expect(screen.getByRole("tab", { name: "未读" }).getAttribute("aria-selected")).toBe("true");
  });

  it("opens the target immediately while the read receipt is still pending", async () => {
    const markRead = deferred<unknown>();
    let readID = "";
    let readToken = "";
    mockedRequest.mockImplementation((path: string, opts?: { method?: string; token?: string }) => {
      if (path.startsWith("/api/notifications?")) {
        return Promise.resolve({ items: [notification(1, "bob")], unread: 1, total: 1 });
      }
      if (path === "/api/notifications/1/read" && opts?.method === "POST") {
        readID = "1";
        readToken = opts.token ?? "";
        return markRead.promise;
      }
      return Promise.resolve({});
    });

    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: /bob/ }));
    expect(screen.getByTestId("location").textContent).toBe("/u/11");
    await waitFor(() => expect(readID).toBe("1"));
    expect(readToken).toBe("token-a");

    markRead.resolve(undefined);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.getByTestId("location").textContent).toBe("/u/11");
  });

  it("still opens the target when the read receipt fails", async () => {
    mockedRequest.mockImplementation((path: string, opts?: { method?: string }) => {
      if (path.startsWith("/api/notifications?")) {
        return Promise.resolve({ items: [notification(1, "bob")], unread: 1, total: 1 });
      }
      if (path === "/api/notifications/1/read" && opts?.method === "POST") {
        return Promise.reject(new Error("offline"));
      }
      return Promise.resolve({});
    });

    renderPage();
    fireEvent.click(await screen.findByRole("button", { name: /bob/ }));
    expect(screen.getByTestId("location").textContent).toBe("/u/11");
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.getByTestId("location").textContent).toBe("/u/11");
  });

  it("shows an error toast and keeps unread state when read-all fails", async () => {
    let readAllCalls = 0;
    mockedRequest.mockImplementation((path: string, opts?: { method?: string }) => {
      if (path.startsWith("/api/notifications?")) {
        return Promise.resolve({ items: [notification(1, "bob")], unread: 1, total: 1 });
      }
      if (path === "/api/notifications/read-all" && opts?.method === "POST") {
        readAllCalls += 1;
        return Promise.reject(new ApiError(503, "unavailable", "服务暂时不可用"));
      }
      return Promise.resolve({});
    });
    renderPage();
    expect(await screen.findByText("bob")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /全部已读/ }));
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("服务暂时不可用");
    expect(readAllCalls).toBe(1);
    expect(screen.getByText("1 条未读")).toBeTruthy();
    await waitFor(() =>
      expect(screen.getByRole("button", { name: /全部已读/ }).hasAttribute("disabled")).toBe(false),
    );
  });
});
