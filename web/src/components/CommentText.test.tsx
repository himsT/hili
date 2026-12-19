import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CommentText } from "./CommentText";

afterEach(cleanup);

describe("CommentText", () => {
  it("replaces known emoji tokens and keeps unknown ones as text", () => {
    const { container } = render(
      <CommentText
        content="你好 :smile: 和 :unknown:"
        emojis={[
          {
            id: 1,
            name: "smile",
            url: "https://cdn.example/s.png",
            is_public: true,
            is_mine: false,
            created_at: "2026-12-18T00:00:00Z",
          },
        ]}
      />,
    );
    expect(container.textContent).toContain("你好");
    expect(container.textContent).toContain(":unknown:");
    const img = container.querySelector("img");
    expect(img?.getAttribute("src")).toBe("https://cdn.example/s.png");
    expect(img?.getAttribute("alt")).toBe("smile");
    expect(img?.getAttribute("loading")).toBe("lazy");
    expect(img?.getAttribute("decoding")).toBe("async");
  });

  it("lets a viewer save someone else's emoji but not their own", () => {
    const onAdd = vi.fn();
    const other: import("../lib/api").Emoji = {
      id: 2,
      name: "star",
      url: "https://cdn.example/star.png",
      is_public: true,
      is_mine: false,
      created_at: "2026-12-18T00:00:00Z",
    };
    const { rerender } = render(
      <CommentText content="看 :star:" emojis={[other]} onAddEmoji={onAdd} />,
    );
    fireEvent.click(screen.getByRole("button", { name: "添加表情 star" }));
    expect(onAdd).toHaveBeenCalledWith(other);

    rerender(
      <CommentText
        content="看 :star:"
        emojis={[{ ...other, is_mine: true }]}
        onAddEmoji={onAdd}
      />,
    );
    expect(screen.queryByRole("button", { name: "添加表情 star" })).toBeNull();
  });
});
