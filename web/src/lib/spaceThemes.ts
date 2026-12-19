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

export function backgroundStyle(value: unknown): CSSProperties | undefined {
  if (typeof value !== "string" || value.trim() === "") return undefined;
  const v = value.trim();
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
