import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import Rank from "./Rank";

vi.mock("../lib/session", () => ({
  useSession: () => ({ site: null }),
}));

vi.mock("../lib/api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../lib/api")>();
  return {
    ...actual,
    request: vi.fn(() =>
      Promise.resolve({
        local: [
          {
            id: 1,
            content_type: "video",
            title: "榜首稿件",
            cover_url: null,
            description: null,
            author_name: "作者甲",
            source_platform: null,
            duration_seconds: 60,
            views: 10,
            created_at: "2026-12-19T00:00:00Z",
            stats: { likes: 4, comments: 3, favorites: 2, coins: 1, shares: 5, views: 10 },
            local_heat: 42.5,
            total_heat: 99,
          },
        ],
        total: [],
        half_life_days: 7,
      }),
    ),
  };
});

afterEach(cleanup);

describe("Rank page", () => {
  it("expands and collapses the heat breakdown for a row", async () => {
    render(
      <MemoryRouter>
        <Rank />
      </MemoryRouter>,
    );
    expect(await screen.findByText("榜首稿件")).toBeTruthy();
    const toggle = screen.getByRole("button", { name: "榜首稿件 的热度构成" });
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByText("本站热度只计算这些站内互动，并按半衰期衰减。")).toBeTruthy();
    expect(screen.getByText("5")).toBeTruthy();
    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByText("本站热度只计算这些站内互动，并按半衰期衰减。")).toBeNull();
  });
});
