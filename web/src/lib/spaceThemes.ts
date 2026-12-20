import type { CSSProperties } from "react";

export type SpaceTheme = {
  id: string;
  name: string;
  note: string;
  upper: string;
  lower: string;
  overall: string;
};

export const SPACE_THEMES: SpaceTheme[] = [
  { id: "paper", name: "纸白", note: "默认留白", upper: "", lower: "", overall: "" },
  { id: "mist", name: "晨雾", note: "清透蓝灰", upper: "#eef3f8", lower: "#fafcff", overall: "" },
  { id: "sand", name: "暖砂", note: "柔和米色", upper: "#f8f4ec", lower: "#fffdf9", overall: "" },
  { id: "sea", name: "海盐", note: "冷调青白", upper: "#e9f3f4", lower: "#f9fdfd", overall: "" },
  { id: "dusk", name: "薄暮", note: "轻紫层次", upper: "#f0edf8", lower: "#fdfcff", overall: "" },
  { id: "celadon", name: "青瓷", note: "整幅浅绿", upper: "", lower: "", overall: "#eff6f2" },
];

const SPACE_BACKGROUND_PATTERN =
  /^(#[0-9a-fA-F]{3,8}|rgba?\([0-9.,% /]+\)|hsla?\([0-9.,% /]+\)|https?:\/\/[^\s"'()\\{};]+)$/;

export function isValidSpaceBackground(value: string): boolean {
  const trimmed = value.trim();
  return trimmed === "" || SPACE_BACKGROUND_PATTERN.test(trimmed);
}

export function validateSpaceCss(raw: string): string {
  const css = raw.trim();
  if (!css) return "";
  if (css.length > 8 * 1024) return "自定义 CSS 最多 8KB";
  const lower = css.toLowerCase();
  if (lower.includes("</style")) return "自定义 CSS 包含不允许的闭合标签";
  if (lower.includes("@import")) return "自定义 CSS 不能引用外部样式表";
  if (lower.includes("javascript:")) return "自定义 CSS 包含不允许的地址";
  return "";
}

export function isSpaceImageBackground(value: string): boolean {
  return /^https?:\/\//i.test(value.trim());
}

export function normalizePickerColor(value: string): string {
  const trimmed = value.trim().toLowerCase();
  if (/^#[0-9a-f]{6}$/.test(trimmed)) return trimmed;
  if (/^#[0-9a-f]{3}$/.test(trimmed)) {
    return `#${trimmed
      .slice(1)
      .split("")
      .map((ch) => ch + ch)
      .join("")}`;
  }
  return "#ffffff";
}

export function backgroundStyle(value: unknown): CSSProperties | undefined {
  if (typeof value !== "string" || value.trim() === "") return undefined;
  const v = value.trim();
  if (!isValidSpaceBackground(v)) return undefined;
  if (v.startsWith("http://") || v.startsWith("https://")) {
    return {
      backgroundImage: `url("${v.replace(/"/g, "%22")}")`,
      backgroundSize: "cover",
      backgroundPosition: "center",
    };
  }
  return { background: v };
}

function normalize(value: string) {
  return value.trim().toLowerCase();
}

export function spaceThemeMatches(
  theme: SpaceTheme,
  upper: string,
  lower: string,
  overall: string,
) {
  return (
    normalize(theme.upper) === normalize(upper) &&
    normalize(theme.lower) === normalize(lower) &&
    normalize(theme.overall) === normalize(overall)
  );
}
