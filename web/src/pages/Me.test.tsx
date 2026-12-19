import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { request } from "../lib/api";
import Me from "./Me";

vi.mock("../lib/session", () => ({
  useSession: () => ({
    profileId: "profile-1",
    current: {
      token: "token",
      account: {
        uid: 1,
        username: "alice",
        email: "alice@example.test",
        email_verified_at: "2026-12-18T00:00:00Z",
        is_admin: false,
        avatar_url: null,
        bio: null,
        location_city: null,
        ip_location: "上海",
        global_settings: {},
        space_settings: {},
        created_at: "2026-12-18T00:00:00Z",
      },
      profiles: [{ id: "profile-1", name: "默认", is_default: true }],
    },
  }),
}));

vi.mock("../lib/api", () => ({
  request: vi.fn(),
}));

function defaultRequest(path: string) {
  if (path.startsWith("/api/me/history")) return Promise.resolve({ total: 7 });
  if (path.includes("kind=favorite")) return Promise.resolve({ total: 5 });
  if (path.includes("kind=like")) return Promise.resolve({ total: 4 });
  if (path === "/api/messages") return Promise.resolve({ items: [], unread: 2 });
  if (path === "/api/notifications/unread") return Promise.resolve({ count: 1 });
  return Promise.resolve({ items: [] });
}

const mockedRequest = vi.mocked(request);

beforeEach(() => {
  mockedRequest.mockReset();
  mockedRequest.mockImplementation(defaultRequest);
});

afterEach(() => {
  cleanup();
  mockedRequest.mockReset();
  mockedRequest.mockImplementation(defaultRequest);
});

describe("Me page", () => {
  it("lists personal links and shows real counts", async () => {
    render(
      <MemoryRouter>
        <Me />
      </MemoryRouter>,
    );
    const links = screen.getAllByRole("link").map((a) => a.getAttribute("href"));
    for (const target of [
      "/u/1",
      "/history",
      "/library?kind=like",
      "/library?kind=favorite",
      "/messages",
      "/notifications",
      "/publish",
      "/publish/post",
      "/settings",
    ]) {
      expect(links).toContain(target);
    }
    expect(screen.getByText("alice")).toBeTruthy();
    expect(screen.getByText("个人主页")).toBeTruthy();
    for (const value of ["7", "5", "4", "2", "1"]) {
      expect(await screen.findByText(value)).toBeTruthy();
    }
    expect(screen.getByText("上海")).toBeTruthy();
  });

  it("shows metric placeholders while the overview loads", () => {
    mockedRequest.mockImplementation(() => new Promise(() => {}));
    render(
      <MemoryRouter>
        <Me />
      </MemoryRouter>,
    );
    expect(document.querySelectorAll(".me-metric-shimmer").length).toBe(5);
    expect(screen.queryByText("暂时读不到")).toBeNull();
  });

  it("shows a retry notice when a count request fails and recovers", async () => {
    mockedRequest.mockImplementation((path: string) => {
      if (path.startsWith("/api/me/history")) return Promise.reject(new Error("offline"));
      return defaultRequest(path);
    });
    render(
      <MemoryRouter>
        <Me />
      </MemoryRouter>,
    );
    expect(await screen.findByText("部分概览数据没有读到。")).toBeTruthy();
    expect(screen.getByText("暂时读不到")).toBeTruthy();

    mockedRequest.mockImplementation(defaultRequest);
    fireEvent.click(screen.getByRole("button", { name: "重新读取" }));
    await waitFor(() => expect(screen.queryByText("部分概览数据没有读到。")).toBeNull());
    expect(await screen.findByText("7")).toBeTruthy();
  });
});
