export type HistoryDayGroup<T> = {
  key: string;
  label: string;
  items: T[];
};

export function historyDayLabel(value: string, now = new Date()): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "更早";
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const startOfDay = new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
  const diff = Math.round((startOfToday - startOfDay) / 86400000);
  if (diff === 0) return "今天";
  if (diff === 1) return "昨天";
  if (date.getFullYear() === now.getFullYear()) {
    return `${date.getMonth() + 1} 月 ${date.getDate()} 日`;
  }
  return `${date.getFullYear()} 年 ${date.getMonth() + 1} 月 ${date.getDate()} 日`;
}

export function groupHistoryByDay<T extends { updated_at: string }>(
  items: T[],
  now = new Date(),
): HistoryDayGroup<T>[] {
  const groups: HistoryDayGroup<T>[] = [];
  for (const item of items) {
    const date = new Date(item.updated_at);
    const key = Number.isNaN(date.getTime())
      ? "invalid"
      : `${date.getFullYear()}-${date.getMonth()}-${date.getDate()}`;
    let group = groups.find((entry) => entry.key === key);
    if (!group) {
      group = { key, label: historyDayLabel(item.updated_at, now), items: [] };
      groups.push(group);
    }
    group.items.push(item);
  }
  return groups;
}
