import { useCallback, useEffect, useMemo, useRef, useState, type ComponentType, type Ref, type RefObject, type SyntheticEvent } from "react";
import { Maximize2, Minimize2 } from "lucide-react";
import { I18nProvider } from "@videojs/react/i18n";
import "@videojs/react/i18n/locales/zh-CN/register";
import { Video, VideoPlayer, NeutralVideoSkin } from "@videojs/react/video";
import type { DashVideoProps } from "@videojs/react/media/dash-video";
import "@videojs/react/video/neutral-skin.css";
import type { Danmaku } from "../lib/api";
import { DanmakuLayer } from "./DanmakuLayer";
import { readPlaybackRate, savePlaybackRate } from "../lib/playback";

// Single-file YouTube DASH segments can be tens of megabytes. dash.js aborts a
// fragment after 20 seconds by default, which turns a slow source into an
// endless retry loop; 0 disables the request timeout.
const DASH_ENGINE = {
  streaming: {
    fragmentRequestTimeout: 0,
  },
};

type DashRendition = {
  id?: string;
  selected?: boolean;
  active?: boolean;
};

type DashRenditionList = EventTarget & {
  [Symbol.iterator]?: () => Iterator<DashRendition>;
};

type DashAdapterLike = {
  engine?: {
    on?: (event: string, listener: (event: unknown) => void) => void;
    off?: (event: string, listener: (event: unknown) => void) => void;
  };
  videoRenditions?: DashRenditionList;
};

type LazyDashVideo = ComponentType<DashVideoProps & { ref?: Ref<HTMLVideoElement> }>;

type Props = {
  src: string;
  mode: "dash" | "direct" | "hls";
  poster?: string;
  videoRef?: RefObject<HTMLVideoElement | null>;
  danmaku?: Danmaku[];
  danmakuEnabled?: boolean;
  danmakuOpacity?: number;
  startTime?: number;
  autoplay?: boolean;
  onError?: () => void;
};

function HlsVideo({
  src,
  poster,
  autoplay,
  attach,
  onLoadedMetadata,
  onError,
}: {
  src: string;
  poster?: string;
  autoplay: boolean;
  attach: (el: HTMLVideoElement | null) => void;
  onLoadedMetadata?: (e: SyntheticEvent<HTMLVideoElement>) => void;
  onError?: () => void;
}) {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const callbacks = useRef({ attach, onLoadedMetadata, onError });
  callbacks.current = { attach, onLoadedMetadata, onError };

  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    callbacks.current.attach(video);
    let hls: import("hls.js").default | null = null;
    let destroyed = false;
    if (video.canPlayType("application/vnd.apple.mpegurl")) {
      video.src = src;
    } else {
      import("hls.js")
        .then(({ default: Hls }) => {
          if (destroyed) return;
          if (!Hls.isSupported()) {
            callbacks.current.onError?.();
            return;
          }
          hls = new Hls({ enableWorker: true });
          hls.on(Hls.Events.ERROR, (_event, data) => {
            if (data.fatal) callbacks.current.onError?.();
          });
          hls.loadSource(src);
          hls.attachMedia(video);
        })
        .catch(() => callbacks.current.onError?.());
    }
    return () => {
      destroyed = true;
      if (hls) hls.destroy();
      callbacks.current.attach(null);
    };
  }, [src]);

  return (
    <video
      ref={videoRef}
      className="hls-video"
      controls
      controlsList="nofullscreen"
      playsInline
      poster={poster}
      autoPlay={autoplay}
      onLoadedMetadata={onLoadedMetadata}
      onError={onError}
    />
  );
}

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
  const [DashVideoComp, setDashVideoComp] = useState<LazyDashVideo | null>(null);
  const [dashAdapter, setDashAdapter] = useState<DashAdapterLike | null>(null);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const onErrorRef = useRef(onError);
  onErrorRef.current = onError;
  const dashSource = useMemo(
    () => ({ src, engine: { dashJs: DASH_ENGINE } }),
    [src],
  );
  const attachDash = useCallback((adapter: DashAdapterLike | null) => {
    setDashAdapter(adapter);
  }, []);

  useEffect(() => {
    if (mode !== "dash" || DashVideoComp) return;
    let alive = true;
    import("@videojs/react/media/dash-video")
      .then(({ DashVideo }) => {
        if (alive) setDashVideoComp(() => DashVideo as LazyDashVideo);
      })
      .catch(() => {
        if (alive) onErrorRef.current?.();
      });
    return () => {
      alive = false;
    };
  }, [mode, DashVideoComp]);

  useEffect(() => {
    const engine = dashAdapter?.engine;
    if (!engine?.on) return;
    let fired = false;
    const fail = () => {
      if (fired) return;
      fired = true;
      onErrorRef.current?.();
    };
    engine.on("error", fail);
    engine.on("playbackError", fail);
    return () => {
      engine.off?.("error", fail);
      engine.off?.("playbackError", fail);
    };
  }, [dashAdapter]);

  useEffect(() => {
    const list = dashAdapter?.videoRenditions;
    if (!list || typeof list[Symbol.iterator] !== "function") return;
    let saved = "";
    try {
      saved = localStorage.getItem("hili.quality.v1") ?? "";
    } catch {
      saved = "";
    }
    let applied = false;
    let timer = 0;
    const items = () => Array.from(list as unknown as Iterable<DashRendition>);
    const applySaved = () => {
      if (applied || !saved) return;
      const match = items().find((item) => item.id === saved);
      if (!match) return;
      applied = true;
      if (!match.selected) match.selected = true;
    };
    const onAdd = () => {
      if (applied) return;
      window.clearTimeout(timer);
      timer = window.setTimeout(applySaved, 0);
    };
    const onChange = () => {
      const selected = items().find((item) => item.selected);
      try {
        if (selected?.id) localStorage.setItem("hili.quality.v1", selected.id);
        else localStorage.removeItem("hili.quality.v1");
      } catch {
        // private mode may block storage
      }
    };
    list.addEventListener("addrendition", onAdd);
    list.addEventListener("change", onChange);
    applySaved();
    return () => {
      window.clearTimeout(timer);
      list.removeEventListener("addrendition", onAdd);
      list.removeEventListener("change", onChange);
    };
  }, [dashAdapter]);

  useEffect(() => {
    const video = videoEl;
    if (!video) return;
    let saved = readPlaybackRate();
    const apply = () => {
      if (Math.abs(video.playbackRate - saved) < 0.001) return;
      try {
        video.playbackRate = saved;
      } catch {
        // some streams reject rate changes until metadata is ready
      }
    };
    const onRateChange = () => {
      const next = video.playbackRate;
      if (!Number.isFinite(next) || Math.abs(next - saved) < 0.001) return;
      saved = next;
      savePlaybackRate(next);
    };
    apply();
    video.addEventListener("ratechange", onRateChange);
    video.addEventListener("loadedmetadata", apply);
    return () => {
      video.removeEventListener("ratechange", onRateChange);
      video.removeEventListener("loadedmetadata", apply);
    };
  }, [videoEl]);

  const attach = useCallback(
    (el: HTMLVideoElement | null) => {
      setVideoEl(el);
      if (videoRef) videoRef.current = el;
    },
    [videoRef],
  );

  const toggleRootFullscreen = useCallback(() => {
    const el = rootRef.current as (HTMLDivElement & { webkitRequestFullscreen?: () => void }) | null;
    if (!el) return;
    if (document.fullscreenElement) {
      const exit = document.exitFullscreen?.();
      if (exit) exit.catch(() => undefined);
      return;
    }
    if (el.requestFullscreen) el.requestFullscreen().catch(() => undefined);
    else el.webkitRequestFullscreen?.();
  }, []);

  useEffect(() => {
    const root = rootRef.current;
    if (!root) return;

    // Video.js fullscreens its inner media container. Keep the wrapper as the
    // fullscreen element so the danmaku canvas and the controls stay together.
    const onClick = (event: MouseEvent) => {
      const target = event.target as Element | null;
      if (!target || !target.closest(".media-fullscreen-button")) return;
      event.preventDefault();
      event.stopPropagation();
      toggleRootFullscreen();
    };

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key.toLowerCase() !== "f" || event.ctrlKey || event.metaKey || event.altKey) return;
      const target = event.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.isContentEditable)
      ) {
        return;
      }
      if (!root.contains(document.activeElement) && document.activeElement !== document.body) return;
      event.preventDefault();
      event.stopPropagation();
      toggleRootFullscreen();
    };

    root.addEventListener("click", onClick, true);
    root.addEventListener("keydown", onKeyDown, true);
    return () => {
      root.removeEventListener("click", onClick, true);
      root.removeEventListener("keydown", onKeyDown, true);
    };
  }, [toggleRootFullscreen]);

  useEffect(() => {
    const onFullscreen = () => {
      const root = rootRef.current;
      if (root) {
        const active = document.fullscreenElement === root;
        setIsFullscreen(active);
        const button = root.querySelector<HTMLElement>(".media-fullscreen-button");
        if (button) {
          if (active) {
            button.setAttribute("data-fullscreen", "");
            button.setAttribute("aria-label", "退出全屏");
          } else {
            button.removeAttribute("data-fullscreen");
            button.setAttribute("aria-label", "全屏");
          }
        }
      }
      const orientation = screen.orientation as ScreenOrientation & {
        lock?: (value: string) => Promise<void>;
        unlock?: () => void;
      };
      if (document.fullscreenElement && window.innerWidth < 900 && orientation?.lock) {
        orientation.lock("landscape").catch(() => undefined);
      } else if (!document.fullscreenElement && orientation?.unlock) {
        try {
          orientation.unlock();
        } catch {
          // not locked
        }
      }
    };
    document.addEventListener("fullscreenchange", onFullscreen);
    document.addEventListener("webkitfullscreenchange", onFullscreen);
    return () => {
      document.removeEventListener("fullscreenchange", onFullscreen);
      document.removeEventListener("webkitfullscreenchange", onFullscreen);
    };
  }, []);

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

  if (mode === "hls") {
    return (
      <div className="hili-player" ref={rootRef}>
        <HlsVideo
          src={src}
          poster={poster}
          autoplay={autoplay}
          attach={attach}
          onLoadedMetadata={seekStart}
          onError={onError}
        />
        <button
          type="button"
          className="hls-fullscreen"
          onClick={toggleRootFullscreen}
          aria-label={isFullscreen ? "退出全屏" : "全屏"}
          title={isFullscreen ? "退出全屏" : "全屏"}
        >
          {isFullscreen ? (
            <Minimize2 size={16} strokeWidth={1.7} />
          ) : (
            <Maximize2 size={16} strokeWidth={1.7} />
          )}
        </button>
        <DanmakuLayer
          video={videoEl}
          items={danmaku}
          enabled={danmakuEnabled}
          opacity={danmakuOpacity}
        />
      </div>
    );
  }

  if (mode === "dash") {
    return (
      <div className="hili-player" ref={rootRef}>
        {DashVideoComp ? (
          <I18nProvider locale="zh-CN">
            <VideoPlayer poster={poster}>
              <NeutralVideoSkin>
                <DashVideoComp
                  ref={attach}
                  mediaRef={attachDash}
                  source={dashSource}
                  playsInline
                  poster={poster}
                  autoPlay={autoplay}
                  onLoadedMetadata={seekStart}
                  onError={onError}
                />
              </NeutralVideoSkin>
            </VideoPlayer>
          </I18nProvider>
        ) : (
          <div className="player-loading">正在装载播放器</div>
        )}
        <DanmakuLayer
          video={videoEl}
          items={danmaku}
          enabled={danmakuEnabled}
          opacity={danmakuOpacity}
        />
      </div>
    );
  }

  return (
    <div className="hili-player" ref={rootRef}>
      <I18nProvider locale="zh-CN">
        <VideoPlayer poster={poster}>
          <NeutralVideoSkin>
            <Video
              ref={attach}
              src={src}
              playsInline
              poster={poster}
              autoPlay={autoplay}
              onLoadedMetadata={seekStart}
              onError={onError}
            />
          </NeutralVideoSkin>
        </VideoPlayer>
      </I18nProvider>
      <DanmakuLayer
        video={videoEl}
        items={danmaku}
        enabled={danmakuEnabled}
        opacity={danmakuOpacity}
      />
    </div>
  );
}
