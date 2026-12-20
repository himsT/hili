import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { BackToTop } from "./BackToTop";

function setScrollY(value: number) {
  Object.defineProperty(window, "scrollY", { configurable: true, value });
}

beforeEach(() => {
  setScrollY(0);
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("BackToTop", () => {
  it("shows after scrolling, hides around form fields and scrolls to top", () => {
    const scrollTo = vi.spyOn(window, "scrollTo").mockImplementation(() => undefined);
    render(<BackToTop />);
    expect(screen.queryByRole("button", { name: "回到顶部" })).toBeNull();

    setScrollY(900);
    fireEvent.scroll(window);
    const button = screen.getByRole("button", { name: "回到顶部" });
    expect(button.textContent).toContain("顶部");
    fireEvent.click(button);
    expect(scrollTo).toHaveBeenCalledWith({ top: 0, behavior: "smooth" });

    const input = document.createElement("input");
    document.body.appendChild(input);
    fireEvent.focusIn(input);
    expect(screen.queryByRole("button", { name: "回到顶部" })).toBeNull();
    fireEvent.focusOut(input);
    input.remove();
    expect(screen.getByRole("button", { name: "回到顶部" })).toBeTruthy();

    setScrollY(200);
    fireEvent.scroll(window);
    expect(screen.queryByRole("button", { name: "回到顶部" })).toBeNull();
  });

  it("uses instant scrolling when reduced motion is preferred", () => {
    vi.stubGlobal(
      "matchMedia",
      vi.fn(() => ({ matches: true }) as MediaQueryList),
    );
    const scrollTo = vi.spyOn(window, "scrollTo").mockImplementation(() => undefined);
    render(<BackToTop />);
    setScrollY(900);
    fireEvent.scroll(window);
    fireEvent.click(screen.getByRole("button", { name: "回到顶部" }));
    expect(scrollTo).toHaveBeenCalledWith({ top: 0, behavior: "auto" });
  });
});
