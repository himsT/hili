import { describe, expect, it } from "vitest";
import { safeNextPath } from "./next";

describe("safeNextPath", () => {
  it("keeps same-origin paths with query and hash", () => {
    expect(safeNextPath("/library?kind=like")).toBe("/library?kind=like");
    expect(safeNextPath("/v/1?t=2#comments")).toBe("/v/1?t=2#comments");
    expect(safeNextPath("/")).toBe("/");
  });

  it("rejects external, protocol-relative and backslash targets", () => {
    expect(safeNextPath(null)).toBe("/");
    expect(safeNextPath("")).toBe("/");
    expect(safeNextPath("https://example.test/x")).toBe("/");
    expect(safeNextPath("//example.test/x")).toBe("/");
    expect(safeNextPath("/\\example.test")).toBe("/");
    expect(safeNextPath("/\texample.test")).toBe("/");
  });
});
