import { afterEach, describe, expect, it } from "vitest";
import { clampPlaybackRate, readPlaybackRate, savePlaybackRate } from "./playback";

afterEach(() => localStorage.clear());

describe("playback rate preference", () => {
  it("accepts common rates and falls back for invalid values", () => {
    expect(clampPlaybackRate("1.5")).toBe(1.5);
    expect(clampPlaybackRate(2)).toBe(2);
    expect(clampPlaybackRate(0.1)).toBe(1);
    expect(clampPlaybackRate(8)).toBe(1);
    expect(clampPlaybackRate("fast")).toBe(1);
  });

  it("stores a non-default rate and removes it at 1x", () => {
    expect(readPlaybackRate()).toBe(1);
    savePlaybackRate(1.25);
    expect(localStorage.getItem("hili.playback_rate.v1")).toBe("1.25");
    expect(readPlaybackRate()).toBe(1.25);
    savePlaybackRate(1);
    expect(localStorage.getItem("hili.playback_rate.v1")).toBeNull();
    expect(readPlaybackRate()).toBe(1);
  });

  it("ignores corrupted storage values", () => {
    localStorage.setItem("hili.playback_rate.v1", "nope");
    expect(readPlaybackRate()).toBe(1);
  });
});
