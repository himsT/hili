import { describe, expect, it } from "vitest";
import { groupHistoryByDay, historyDayLabel } from "./history";

describe("history date grouping", () => {
  const now = new Date(2026, 11, 19, 12, 0, 0);

  it("labels today, yesterday, dates this year and older years", () => {
    expect(historyDayLabel(new Date(2026, 11, 19, 8, 0, 0).toISOString(), now)).toBe("今天");
    expect(historyDayLabel(new Date(2026, 11, 18, 8, 0, 0).toISOString(), now)).toBe("昨天");
    expect(historyDayLabel(new Date(2026, 10, 2, 8, 0, 0).toISOString(), now)).toBe("11 月 2 日");
    expect(historyDayLabel(new Date(2025, 4, 3, 8, 0, 0).toISOString(), now)).toBe("2025 年 5 月 3 日");
    expect(historyDayLabel("not-a-date", now)).toBe("更早");
  });

  it("keeps API order and puts entries from the same day together", () => {
    const items = [
      { id: 1, updated_at: new Date(2026, 11, 19, 9, 0, 0).toISOString() },
      { id: 2, updated_at: new Date(2026, 11, 18, 9, 0, 0).toISOString() },
      { id: 3, updated_at: new Date(2026, 11, 19, 8, 0, 0).toISOString() },
      { id: 4, updated_at: "bad" },
    ];
    const groups = groupHistoryByDay(items, now);
    expect(groups.map((g) => g.label)).toEqual(["今天", "昨天", "更早"]);
    expect(groups[0].items.map((i) => i.id)).toEqual([1, 3]);
    expect(groups[1].items.map((i) => i.id)).toEqual([2]);
  });
});
