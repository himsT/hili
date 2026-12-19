import { describe, expect, it } from "vitest";
import { formatClockTime, formatRelativeTime } from "./time";

describe("relative time labels", () => {
  const now = new Date(2026, 11, 19, 12, 0, 0);

  it("shows minutes and hours for recent timestamps", () => {
    expect(formatRelativeTime(new Date(2026, 11, 19, 11, 59, 30).toISOString(), now)).toBe("刚刚");
    expect(formatRelativeTime(new Date(2026, 11, 19, 11, 45, 0).toISOString(), now)).toBe("15 分钟前");
    expect(formatRelativeTime(new Date(2026, 11, 19, 9, 0, 0).toISOString(), now)).toBe("3 小时前");
    expect(formatRelativeTime(new Date(2026, 11, 19, 12, 5, 0).toISOString(), now)).toBe("刚刚");
  });

  it("falls back to calendar labels and handles bad input", () => {
    expect(formatRelativeTime(new Date(2026, 11, 18, 8, 0, 0).toISOString(), now)).toBe("昨天");
    expect(formatRelativeTime(new Date(2026, 10, 2, 8, 0, 0).toISOString(), now)).toBe("11 月 2 日");
    expect(formatRelativeTime(new Date(2025, 4, 3, 8, 0, 0).toISOString(), now)).toBe("2025 年 5 月 3 日");
    expect(formatRelativeTime("bad", now)).toBe("--");
    expect(formatClockTime(new Date(2026, 11, 19, 9, 7, 0).toISOString())).toBe("09:07");
  });
});
