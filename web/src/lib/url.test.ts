import { describe, expect, it } from "vitest";
import { isSafeHttpUrl } from "./url";

describe("isSafeHttpUrl", () => {
  it("accepts only absolute http(s) links without credentials", () => {
    expect(isSafeHttpUrl("https://example.test/watch?v=1")).toBe(true);
    expect(isSafeHttpUrl("http://example.test/a")).toBe(true);
    expect(isSafeHttpUrl("  https://example.test/a  ")).toBe(true);
    expect(isSafeHttpUrl("javascript:alert(1)")).toBe(false);
    expect(isSafeHttpUrl("data:text/html,<script>alert(1)</script>")).toBe(false);
    expect(isSafeHttpUrl("//example.test/a")).toBe(false);
    expect(isSafeHttpUrl("https://user:pass@example.test/a")).toBe(false);
    expect(isSafeHttpUrl("https://example.test/" + "a".repeat(2048))).toBe(false);
    expect(isSafeHttpUrl("")).toBe(false);
    expect(isSafeHttpUrl(null)).toBe(false);
  });
});
