import { useEffect, useRef } from "react";
import type { Danmaku } from "../lib/api";

function lowerBound(items: Danmaku[], time: number): number {
  let lo = 0;
  let hi = items.length;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (items[mid].time_seconds < time) lo = mid + 1;
    else hi = mid;
  }
  return lo;
}

export function DanmakuLayer({
  video,
  items,
  enabled,
  opacity,
}: {
  video: HTMLVideoElement | null;
  items: Danmaku[];
  enabled: boolean;
  opacity: number;
}) {
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || !video || !enabled) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    let frame = 0;
    let width = 0;
    let height = 0;
    const dpr = () => window.devicePixelRatio || 1;

    const resize = () => {
      const ratio = dpr();
      width = canvas.clientWidth;
      height = canvas.clientHeight;
      canvas.width = Math.max(1, Math.round(width * ratio));
      canvas.height = Math.max(1, Math.round(height * ratio));
      ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    };
    resize();
    const observer = new ResizeObserver(resize);
    observer.observe(canvas);

    const draw = () => {
      frame = requestAnimationFrame(draw);
      if (!width || !height) return;
      ctx.clearRect(0, 0, width, height);
      if (video.paused && video.currentTime === 0) return;

      const now = video.currentTime;
      const lineHeight = 26;
      const lanes = Math.max(3, Math.floor((height - 60) / lineHeight));
      const start = lowerBound(items, now - 12);
      ctx.font = "600 15px 'Noto Sans SC', 'PingFang SC', sans-serif";
      ctx.textBaseline = "top";
      ctx.globalAlpha = Math.max(0.1, Math.min(1, opacity));

      for (let i = start; i < items.length; i++) {
        const item = items[i];
        const dt = now - item.time_seconds;
        if (dt < 0) break;
        const duration = item.mode === "scroll" ? 8 : 4;
        if (dt > duration) continue;

        const textWidth = ctx.measureText(item.content).width;
        let x: number;
        let y: number;
        if (item.mode === "scroll") {
          x = width - (dt / duration) * (width + textWidth);
          y = (i % lanes) * lineHeight + 6;
        } else if (item.mode === "top") {
          x = (width - textWidth) / 2;
          y = 10 + (i % 3) * lineHeight;
        } else {
          x = (width - textWidth) / 2;
          y = height - 72 - (i % 3) * lineHeight;
        }

        ctx.fillStyle = item.color || "#ffffff";
        ctx.shadowColor = "rgba(0,0,0,0.75)";
        ctx.shadowBlur = 3;
        ctx.fillText(item.content, x, y);
      }
      ctx.globalAlpha = 1;
      ctx.shadowBlur = 0;
    };

    frame = requestAnimationFrame(draw);
    return () => {
      cancelAnimationFrame(frame);
      observer.disconnect();
    };
  }, [video, items, enabled, opacity]);

  if (!enabled) return null;
  return <canvas ref={canvasRef} className="danmaku-layer" aria-hidden="true" />;
}
