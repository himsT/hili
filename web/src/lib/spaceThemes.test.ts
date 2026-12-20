import { describe, expect, it } from "vitest";
import {
  SPACE_THEMES,
  backgroundStyle,
  isSpaceImageBackground,
  isValidSpaceBackground,
  normalizePickerColor,
  spaceThemeMatches,
  validateSpaceCss,
} from "./spaceThemes";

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


  it("validates background formats and normalizes picker colors", () => {
    expect(isValidSpaceBackground("")).toBe(true);
    expect(isValidSpaceBackground(" #eef3f8 ")).toBe(true);
    expect(isValidSpaceBackground("rgba(0, 0, 0, 0.5)")).toBe(true);
    expect(isValidSpaceBackground("https://example.test/bg.jpg")).toBe(true);
    expect(isValidSpaceBackground("not a color")).toBe(false);
    expect(isValidSpaceBackground("javascript:alert(1)")).toBe(false);
    expect(isValidSpaceBackground("https://example.test/bg.jpg;color:red")).toBe(false);
    expect(isValidSpaceBackground("https://example.test/bg.jpg}body{color:red")).toBe(false);
    expect(isValidSpaceBackground("https://example.test/bg.jpg\\")).toBe(false);
    expect(isSpaceImageBackground("https://example.test/a.png")).toBe(true);
    expect(isSpaceImageBackground("#fff")).toBe(false);
    expect(normalizePickerColor("#abc")).toBe("#aabbcc");
    expect(normalizePickerColor(" #A1B2C3 ")).toBe("#a1b2c3");
    expect(normalizePickerColor("rgba(0,0,0,0.5)")).toBe("#ffffff");
    expect(backgroundStyle("javascript:alert(1)")).toBeUndefined();
    expect(backgroundStyle("https://example.test/a.jpg;color:red")).toBeUndefined();
    expect(backgroundStyle("https://example.test/a.jpg")).toEqual({
      backgroundImage: 'url("https://example.test/a.jpg")',
      backgroundSize: "cover",
      backgroundPosition: "center",
    });
  });

  it("validates custom space CSS with the same rules as the server", () => {
    expect(validateSpaceCss("")).toBe("");
    expect(validateSpaceCss(" .name { color: #cf3035; } ")).toBe("");
    expect(validateSpaceCss("</style><script>alert(1)</script>")).toContain("闭合标签");
    expect(validateSpaceCss("@import url('https://evil.test/x.css');")).toContain("外部样式表");
    expect(validateSpaceCss("background: url(javascript:alert(1))")).toContain("地址");
    expect(validateSpaceCss("a".repeat(8 * 1024 + 1))).toContain("8KB");
    expect(validateSpaceCss("@IMPORT 'x.css';")).toContain("外部样式表");
  });
});
