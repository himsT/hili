import { describe, expect, it } from "vitest";
import { SPACE_THEMES, spaceThemeMatches } from "./spaceThemes";

describe("spaceThemes", () => {
  it("matches the default theme only when all three layers are empty", () => {
    const paper = SPACE_THEMES[0];
    expect(spaceThemeMatches(paper, "", "", "")).toBe(true);
    expect(spaceThemeMatches(paper, "  ", "", "")).toBe(true);
    expect(spaceThemeMatches(paper, "#fff", "", "")).toBe(false);
  });

  it("matches colors case-insensitively and rejects custom layers", () => {
    const mist = SPACE_THEMES.find((theme) => theme.id === "mist")!;
    expect(spaceThemeMatches(mist, " #EEF3F8 ", "#FAFCFF", "")).toBe(true);
    expect(spaceThemeMatches(mist, "#eef3f8", "#ffffff", "")).toBe(false);
    expect(spaceThemeMatches(mist, "https://example.test/bg.png", "#fafcff", "")).toBe(false);
  });

  it("includes an overall-layer preset distinct from upper/lower presets", () => {
    const celadon = SPACE_THEMES.find((theme) => theme.id === "celadon")!;
    expect(celadon.upper).toBe("");
    expect(celadon.lower).toBe("");
    expect(celadon.overall).toBe("#eff6f2");
    expect(spaceThemeMatches(celadon, "", "", "#eff6f2")).toBe(true);
  });
});
