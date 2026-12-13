import { Video, VideoPlayer, NeutralVideoSkin } from "@videojs/react/video";
import { DashVideo } from "@videojs/react/media/dash-video";
import "@videojs/react/video/neutral-skin.css";

type Props = {
  src: string;
  mode: "dash" | "direct";
  poster?: string;
};

// Video.js 10 preset: player + skin + media element. DASH and progressive use
// different media components; both share the same control surface.
export default function Player({ src, mode, poster }: Props) {
  return (
    <div className="hili-player">
      <VideoPlayer poster={poster}>
        <NeutralVideoSkin>
          {mode === "dash" ? (
            <DashVideo src={src} playsInline poster={poster} />
          ) : (
            <Video src={src} playsInline poster={poster} />
          )}
        </NeutralVideoSkin>
      </VideoPlayer>
    </div>
  );
}
