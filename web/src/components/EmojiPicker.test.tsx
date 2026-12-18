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

const heart = { ...emoji, id: 2, name: "heart", url: "https://example.test/heart.png" };

describe("EmojiPicker", () => {
  it("opens, picks an emoji and closes on Escape", () => {
    const onPick = vi.fn();
    render(
      <MemoryRouter>
        <EmojiPicker emojis={[emoji, heart]} onPick={onPick} />
      </MemoryRouter>,
    );
    const trigger = screen.getByRole("button", { name: "表情" });
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(trigger);
    expect(trigger.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByRole("listbox", { name: "表情" })).toBeTruthy();
    fireEvent.keyDown(document, { key: "ArrowDown" });
    const options = screen.getAllByRole("option");
    expect(document.activeElement).toBe(options[0]);
    fireEvent.keyDown(document, { key: "ArrowRight" });
    expect(document.activeElement).toBe(options[1]);
    fireEvent.keyDown(document, { key: "ArrowLeft" });
    expect(document.activeElement).toBe(options[0]);
    fireEvent.keyDown(document, { key: "Escape" });
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
    expect(document.activeElement).toBe(trigger);
    fireEvent.click(trigger);
    fireEvent.click(screen.getByRole("option", { name: "smile" }));
    expect(onPick).toHaveBeenCalledWith("smile");
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
  });
});
