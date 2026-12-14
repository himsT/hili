import { useCallback, useState, type RefObject, type SyntheticEvent } from "react";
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
  onError?: () => void;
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
  onError,
}: Props) {
  const [videoEl, setVideoEl] = useState<HTMLVideoElement | null>(null);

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
    <div className="hili-player">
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
              onError={onError}
            />
          ) : (
            <Video
              ref={attach}
              src={src}
              playsInline
              poster={poster}
              autoPlay={autoplay}
              onLoadedMetadata={seekStart}
              onError={onError}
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
    </div>
  );
}
