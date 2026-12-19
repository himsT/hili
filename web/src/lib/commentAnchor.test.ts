import { describe, expect, it } from "vitest";
import { hasAnchorComment, shouldLoadAnchorPage } from "./commentAnchor";

describe("comment anchor loading", () => {
  it("detects whether the target comment is already loaded", () => {
    expect(hasAnchorComment(0, [{ id: 1 }])).toBe(false);
    expect(hasAnchorComment(2, [{ id: 1 }, { id: 2 }])).toBe(true);
    expect(hasAnchorComment(3, [{ id: 1 }])).toBe(false);
  });

  it("loads more pages until the target arrives, then stops", () => {
    const base = { target: 9, loadedCount: 20, total: 80, page: 1, busy: false };
    expect(shouldLoadAnchorPage({ ...base, loadedIDs: [1, 2] })).toBe(true);
    expect(shouldLoadAnchorPage({ ...base, loadedIDs: [1, 9] })).toBe(false);
    expect(shouldLoadAnchorPage({ ...base, busy: true, loadedIDs: [1] })).toBe(false);
    expect(shouldLoadAnchorPage({ ...base, loadedCount: 80, loadedIDs: [1] })).toBe(false);
    expect(shouldLoadAnchorPage({ ...base, page: 5, loadedIDs: [1] })).toBe(false);
  });
});
