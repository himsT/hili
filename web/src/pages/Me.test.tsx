import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import Me from "./Me";

vi.mock("../lib/session", () => ({
  useSession: () => ({
    current: {
      account: {
        uid: 1,
        username: "alice",
        email: "alice@example.test",
        is_admin: false,
        avatar_url: null,
        created_at: "2026-12-18T00:00:00Z",
      },
    },
  }),
}));

afterEach(cleanup);

describe("Me page", () => {
  it("lists personal links for profile, history, likes, favorites and private messages", () => {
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
      "/settings",
    ]) {
      expect(links).toContain(target);
    }
    expect(screen.getByText("alice")).toBeTruthy();
    expect(screen.getByText("个人主页")).toBeTruthy();
  });
});
