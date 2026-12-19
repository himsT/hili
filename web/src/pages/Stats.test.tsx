import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { request, type VideoStats } from "../lib/api";
import Stats from "./Stats";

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

const stats: VideoStats = {
  video: { id: 1, content_type: "video", title: "测试稿件", cover_url: null },
  totals: { views: 50, likes: 12, comments: 3, favorites: 4, coins: 5, shares: 2 },
  days: [
    { date: "2026-12-17", views: 10, likes: 2, comments: 0, favorites: 1, coins: 0, shares: 0 },
    { date: "2026-12-18", views: 20, likes: 5, comments: 1, favorites: 2, coins: 1, shares: 1 },
    { date: "2026-12-19", views: 20, likes: 5, comments: 2, favorites: 1, coins: 4, shares: 1 },
  ],
};

beforeEach(() => {
  mockedRequest.mockReset();
  mockedRequest.mockResolvedValue(stats);
});

afterEach(cleanup);

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/v/1/stats"]}>
      <Routes>
        <Route path="/v/:id/stats" element={<Stats />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("Stats page", () => {
  it("switches chart metrics and shows the hovered or focused day", async () => {
    renderPage();
    expect(await screen.findByText("测试稿件")).toBeTruthy();
    expect(screen.getByText("单日最高")).toBeTruthy();
    expect(screen.getByText("20")).toBeTruthy();

    fireEvent.click(screen.getByRole("tab", { name: "点赞" }));
    expect(screen.getByText("点赞趋势")).toBeTruthy();
    expect(screen.getByText("单日最高")).toBeTruthy();

    const day = screen.getByRole("button", { name: "2026-12-17 点赞 2" });
    fireEvent.mouseEnter(day);
    expect(screen.getByText("2026-12-17")).toBeTruthy();
    expect(day.getAttribute("data-active")).toBe("true");

    fireEvent.mouseLeave(day);
    expect(screen.getByText("单日最高")).toBeTruthy();

    fireEvent.focus(screen.getByRole("button", { name: "2026-12-19 点赞 5" }));
    expect(screen.getByText("2026-12-19")).toBeTruthy();
  });
});
