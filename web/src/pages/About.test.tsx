import { cleanup, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import About from "./About";

vi.mock("../lib/session", () => ({
  useSession: () => ({ site: { site_name: "测试站" } }),
}));

afterEach(cleanup);

describe("About page", () => {
  it("lists principles and open source projects", () => {
    render(
      <MemoryRouter>
        <About />
      </MemoryRouter>,
    );
    expect(screen.getByRole("heading", { level: 1, name: "测试站" })).toBeTruthy();
    expect(screen.getByText("不储存媒体文件")).toBeTruthy();
    expect(screen.getByText("版权与合规")).toBeTruthy();
    const links = screen.getAllByRole("link").map((a) => a.getAttribute("href"));
    expect(links).toContain("/");
    expect(links).toContain("https://github.com/yt-dlp/yt-dlp");
    expect(screen.getByText("Video.js React")).toBeTruthy();
  });
});
