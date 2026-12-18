import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";
import { EmojiPicker } from "./EmojiPicker";

afterEach(cleanup);

const emoji = {
  id: 1,
  name: "smile",
  url: "https://example.test/smile.png",
  is_public: true,
  is_mine: false,
  created_at: "2026-12-18T00:00:00Z",
};

describe("EmojiPicker", () => {
  it("opens, picks an emoji and closes on Escape", () => {
    const onPick = vi.fn();
    render(
      <MemoryRouter>
        <EmojiPicker emojis={[emoji]} onPick={onPick} />
      </MemoryRouter>,
    );
    const trigger = screen.getByRole("button", { name: "表情" });
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(trigger);
    expect(trigger.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByRole("listbox", { name: "表情" })).toBeTruthy();
    fireEvent.keyDown(document, { key: "Escape" });
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
    expect(document.activeElement).toBe(trigger);
    fireEvent.click(trigger);
    fireEvent.click(screen.getByRole("option", { name: "smile" }));
    expect(onPick).toHaveBeenCalledWith("smile");
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
  });
});
