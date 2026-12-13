import { useCallback, useState, type RefObject } from "react";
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
};

export default function Player({
  src,
  mode,
  poster,
  videoRef,
  danmaku = [],
  danmakuEnabled = false,
  danmakuOpacity = 0.85,
}: Props) {
  const [videoEl, setVideoEl] = useState<HTMLVideoElement | null>(null);

  const attach = useCallback(
    (el: HTMLVideoElement | null) => {
      setVideoEl(el);
      if (videoRef) videoRef.current = el;
    },
    [videoRef],
  );

  return (
    <div className="hili-player">
      <VideoPlayer poster={poster}>
        <NeutralVideoSkin>
          {mode === "dash" ? (
            <DashVideo ref={attach} src={src} playsInline poster={poster} />
          ) : (
            <Video ref={attach} src={src} playsInline poster={poster} />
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
