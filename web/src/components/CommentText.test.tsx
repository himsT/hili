import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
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
});
