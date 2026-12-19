import { describe, expect, it } from "vitest";
import { isAuthPath, isPublicPath } from "./routes";

describe("route visibility", () => {
  it("lets guests browse the home feed, search, watch, spaces, rank and about", () => {
    expect(isPublicPath("/")).toBe(true);
    expect(isPublicPath("/rank")).toBe(true);
    expect(isPublicPath("/v/4")).toBe(true);
    expect(isPublicPath("/u/1")).toBe(true);
    expect(isPublicPath("/about")).toBe(true);
    expect(isPublicPath("/login")).toBe(true);
  });

  it("keeps account pages behind the login guard", () => {
    expect(isPublicPath("/publish")).toBe(false);
    expect(isPublicPath("/library")).toBe(false);
    expect(isPublicPath("/messages/2")).toBe(false);
    expect(isPublicPath("/settings")).toBe(false);
    expect(isPublicPath("/admin")).toBe(false);
    expect(isAuthPath("/reset-password")).toBe(true);
    expect(isAuthPath("/settings")).toBe(false);
  });
});
