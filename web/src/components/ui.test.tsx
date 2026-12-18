import { cleanup, fireEvent, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { AvatarImage } from "./ui";

afterEach(cleanup);

describe("AvatarImage", () => {
  it("shows the first letter when there is no source", () => {
    const { container, queryByRole } = render(
      <AvatarImage src={null} name="alice" className="av" fallbackClassName="av fallback" />,
    );
    expect(container.querySelector("img")).toBeNull();
    expect(queryByRole("img")).toBeNull();
    expect(container.textContent).toBe("A");
    expect(container.querySelector(".fallback")).toBeTruthy();
  });

  it("falls back after an image error", () => {
    const { container } = render(
      <AvatarImage
        src="https://cdn.example/missing.png"
        name="bob"
        className="av"
        fallbackClassName="av fallback"
      />,
    );
    const img = container.querySelector("img") as HTMLImageElement;
    expect(img.getAttribute("decoding")).toBe("async");
    expect(img.getAttribute("loading")).toBe("lazy");
    fireEvent.error(img);
    expect(container.querySelector("img")).toBeNull();
    expect(container.textContent).toBe("B");
  });

  it("uses eager loading for the main avatar", () => {
    const { container } = render(
      <AvatarImage src="https://cdn.example/a.png" name="eve" className="av" fallbackClassName="fallback" eager />,
    );
    expect(container.querySelector("img")?.getAttribute("loading")).toBe("eager");
  });
});
