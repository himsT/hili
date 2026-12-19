import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Link, MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import Library from "./Library";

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
    request: vi.fn((path: string) => {
      if (path.startsWith("/api/me/library")) return Promise.resolve({ items: [], total: 0 });
      if (path.startsWith("/api/me/groups")) return Promise.resolve({ items: [] });
      return Promise.resolve({});
    }),
  };
});

afterEach(cleanup);

function LocationProbe() {
  const location = useLocation();
  return (
    <>
      <div data-testid="location">{location.pathname + location.search}</div>
      <Link to="/library">favorites-link</Link>
    </>
  );
}

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <LocationProbe />
      <Routes>
        <Route path="/library" element={<Library />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("Library page", () => {
  it("reads the active tab from the URL and writes tab changes back", async () => {
    renderAt("/library?kind=like");
    expect(await screen.findByRole("heading", { name: "点赞" })).toBeTruthy();
    expect(screen.getByTestId("location").textContent).toBe("/library?kind=like");

    fireEvent.click(screen.getByRole("tab", { name: "收藏" }));
    await waitFor(() => expect(screen.getByTestId("location").textContent).toBe("/library"));
    expect(screen.getByRole("heading", { name: "收藏" })).toBeTruthy();

    fireEvent.click(screen.getByRole("tab", { name: "点赞" }));
    await waitFor(() => expect(screen.getByTestId("location").textContent).toBe("/library?kind=like"));
  });

  it("updates the tab when only the query string changes", async () => {
    renderAt("/library?kind=like");
    expect(await screen.findByRole("heading", { name: "点赞" })).toBeTruthy();

    fireEvent.click(screen.getByRole("link", { name: "favorites-link" }));
    await waitFor(() => expect(screen.getByTestId("location").textContent).toBe("/library"));
    expect(screen.getByRole("heading", { name: "收藏" })).toBeTruthy();
    expect(screen.getByRole("tab", { name: "收藏" }).getAttribute("aria-selected")).toBe("true");
  });
});
