import { useCallback, useEffect, useRef, useState, type RefObject, type SyntheticEvent } from "react";
import { Maximize2, Minimize2 } from "lucide-react";
import { Video, VideoPlayer, NeutralVideoSkin } from "@videojs/react/video";
import { DashVideo } from "@videojs/react/media/dash-video";
import "@videojs/react/video/neutral-skin.css";
import type { Danmaku } from "../lib/api";
import { DanmakuLayer } from "./DanmakuLayer";

type Props = {
  src: string;
  mode: "dash" | "direct";
  poster?: string;
  videoRef?: RefObject<HTMLVideoElement | null>;
  danmaku?: Danmaku[];
  danmakuEnabled?: boolean;
  danmakuOpacity?: number;
  startTime?: number;
  autoplay?: boolean;
};

export default function Player({
  src,
  mode,
  poster,
  videoRef,
  danmaku = [],
  danmakuEnabled = false,
  danmakuOpacity = 0.85,
  startTime = 0,
  autoplay = false,
}: Props) {
  const [videoEl, setVideoEl] = useState<HTMLVideoElement | null>(null);
  const frameRef = useRef<HTMLDivElement>(null);
  const [fullscreen, setFullscreen] = useState(false);

  useEffect(() => {
    const onChange = () => setFullscreen(document.fullscreenElement === frameRef.current);
    document.addEventListener("fullscreenchange", onChange);
    return () => document.removeEventListener("fullscreenchange", onChange);
  }, []);

  async function toggleFullscreen() {
    const frame = frameRef.current;
    if (!frame) return;
    try {
      if (document.fullscreenElement === frame) await document.exitFullscreen();
      else await frame.requestFullscreen();
    } catch {
      // iOS and some embedded browsers only expose video fullscreen
    }
  }

  const attach = useCallback(
    (el: HTMLVideoElement | null) => {
      setVideoEl(el);
      if (videoRef) videoRef.current = el;
    },
    [videoRef],
  );

  const seekStart = (e: SyntheticEvent<HTMLVideoElement>) => {
    const t = Math.max(0, startTime);
    if (t > 0 && Number.isFinite(t)) {
      try {
        e.currentTarget.currentTime = t;
      } catch {
        // metadata may not allow the seek yet; the user can seek manually
      }
    }
  };

  return (
    <div className="hili-player" ref={frameRef}>
      <VideoPlayer poster={poster}>
        <NeutralVideoSkin>
          {mode === "dash" ? (
            <DashVideo
              ref={attach}
              src={src}
              playsInline
              poster={poster}
              autoPlay={autoplay}
              onLoadedMetadata={seekStart}
            />
          ) : (
            <Video
              ref={attach}
              src={src}
              playsInline
              poster={poster}
              autoPlay={autoplay}
              onLoadedMetadata={seekStart}
            />
          )}
        </NeutralVideoSkin>
      </VideoPlayer>
      <DanmakuLayer
        video={videoEl}
        items={danmaku}
        enabled={danmakuEnabled}
        opacity={danmakuOpacity}
      />
      <button
        type="button"
        className="player-fullscreen"
        onClick={toggleFullscreen}
        aria-label={fullscreen ? "退出全屏" : "全屏播放"}
        title={fullscreen ? "退出全屏" : "全屏播放"}
      >
        {fullscreen ? (
          <Minimize2 size={16} strokeWidth={1.8} />
        ) : (
          <Maximize2 size={16} strokeWidth={1.8} />
        )}
      </button>
    </div>
  );
}
