const RATE_KEY = "hili.playback_rate.v1";

export const MIN_PLAYBACK_RATE = 0.25;
export const MAX_PLAYBACK_RATE = 4;

export function clampPlaybackRate(value: unknown): number {
  const rate = typeof value === "number" ? value : Number(value);
  if (!Number.isFinite(rate) || rate < MIN_PLAYBACK_RATE || rate > MAX_PLAYBACK_RATE) {
    return 1;
  }
  return Math.round(rate * 100) / 100;
}

export function readPlaybackRate(): number {
  try {
    const raw = localStorage.getItem(RATE_KEY);
    if (!raw) return 1;
    return clampPlaybackRate(raw);
  } catch {
    return 1;
  }
}

export function savePlaybackRate(value: number): void {
  const rate = clampPlaybackRate(value);
  try {
    if (rate === 1) localStorage.removeItem(RATE_KEY);
    else localStorage.setItem(RATE_KEY, String(rate));
  } catch {
    // private mode may block storage
  }
}
