import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { request, type FeedVideo } from "../lib/api";
import Home from "./Home";

const session = vi.hoisted(() => ({
  profileId: "profile-1",
  current: {
    token: "token",
    account: {
      uid: 1,
      username: "alice",
      global_settings: {} as Record<string, unknown>,
    },
    profiles: [{ id: "profile-1", name: "默认", is_default: true }],
  },
}));

vi.mock("../lib/session", () => ({
  useSession: () => session,
}));

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return { ...actual, request: vi.fn() };
});

const mockedRequest = vi.mocked(request);

const video: FeedVideo = {
  id: 1,
  content_type: "video",
  title: "第一条稿件",
  cover_url: null,
  description: null,
  author_name: "作者",
  source_platform: "demo",
  duration_seconds: 12,
  views: 3,
  created_at: "2026-12-19T00:00:00Z",
};

beforeEach(() => {
  mockedRequest.mockReset();
  mockedRequest.mockImplementation((path: string) => {
    if (path.startsWith("/api/videos?")) {
      return Promise.resolve({
        items: [video],
        continue: [
          {
            ...video,
            id: 2,
            title: "上次看到一半",
            position_seconds: 42,
            progress: 0.5,
            updated_at: "2026-12-19T00:00:00Z",
          },
        ],
      });
    }
    if (path.startsWith("/api/tags")) {
      return Promise.resolve({ items: [{ tag: "go", count: 2 }] });
    }
    return Promise.resolve({});
  });
});

afterEach(cleanup);

describe("Home page", () => {
  it("requests the continue rail with the first feed page and renders a main heading", async () => {
    render(
      <MemoryRouter initialEntries={["/"]}>
        <Home />
      </MemoryRouter>,
    );
    expect(await screen.findByText("第一条稿件")).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1, name: "为你推荐" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "继续观看" })).toBeTruthy();
    const continueLink = screen.getByRole("link", { name: /上次看到一半/ });
    expect(continueLink.getAttribute("href")).toBe("/v/2?t=42");

    const paths = mockedRequest.mock.calls.map(([path]) => String(path));
    const feedPaths = paths.filter((path) => path.startsWith("/api/videos?"));
    expect(feedPaths).toHaveLength(1);
    expect(feedPaths[0]).toContain("include=continue");
    expect(paths).toContain("/api/tags?limit=12");
    expect(paths.some((path) => path.startsWith("/api/me/continue"))).toBe(false);
  });

  it("filters the feed by a hot tag", async () => {
    render(
      <MemoryRouter initialEntries={["/"]}>
        <Home />
      </MemoryRouter>,
    );
    const chip = await screen.findByRole("button", { name: "#go" });
    fireEvent.click(chip);
    await waitFor(() =>
      expect(
        mockedRequest.mock.calls.some(
          ([path]) => String(path).startsWith("/api/videos?") && String(path).includes("tag=go"),
        ),
      ).toBe(true),
    );
    expect(await screen.findByRole("heading", { level: 1, name: "标签 #go" })).toBeTruthy();
  });

  it("falls back to the popular heading when personalization is off", async () => {
    session.current.account.global_settings = { personalized_feed: false };
    render(
      <MemoryRouter initialEntries={["/"]}>
        <Home />
      </MemoryRouter>,
    );
    expect(await screen.findByRole("heading", { level: 1, name: "热门" })).toBeTruthy();
    session.current.account.global_settings = {};
  });

  it("does not request or show the continue rail for a search page", async () => {
    render(
      <MemoryRouter initialEntries={["/?q=测试"]}>
        <Home />
      </MemoryRouter>,
    );
    expect(await screen.findByText("第一条稿件")).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1, name: "搜索结果" })).toBeTruthy();
    expect(screen.queryByText("继续观看")).toBeNull();
    const url = String(
      mockedRequest.mock.calls.map(([path]) => String(path)).find((path) => path.startsWith("/api/videos?")) ?? "",
    );
    expect(url).toContain("q=");
    expect(url).not.toContain("include=continue");
  });
});
