export type Account = {
  uid: number;
  username: string;
  email: string | null;
  email_verified_at: string | null;
  is_admin: boolean;
  global_settings: Record<string, unknown>;
  location_city: string | null;
  ip_location: string | null;
  avatar_url: string | null;
  bio: string | null;
  space_settings: Record<string, unknown>;
  created_at: string;
};

export type Profile = {
  id: string;
  name: string;
  is_default: boolean;
  settings: Record<string, unknown>;
  created_at: string;
};

export type Session = {
  token: string;
  session_id: string;
  account: Account;
  profiles: Profile[];
  default_profile_id: string;
};

export type Site = {
  site_name: string;
  registration_open: boolean;
  personalized_feed_enabled: boolean;
  email_verification_enabled: boolean;
  parsing_enabled?: boolean;
  setup_required: boolean;
};

export type TriggerRule = {
  id: number;
  name: string;
  condition: string;
  action: "log" | "notify";
  action_config: Record<string, unknown>;
  enabled: boolean;
  video_id: number | null;
  last_fired: string | null;
  created_at: string;
};

export type LoginSession = {
  id: string;
  user_agent: string;
  ip: string;
  created_at: string;
  last_seen_at: string;
  current: boolean;
};

export type APIKeyInfo = {
  slot: number;
  present: boolean;
  note: string | null;
  created_at: string | null;
};

export type LogEntry = {
  id: number;
  action: string;
  target_type: string | null;
  target_id: number | null;
  detail: Record<string, unknown>;
  ip_address: string | null;
  created_at: string;
};

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

type RequestOptions = {
  method?: "GET" | "POST" | "PATCH" | "DELETE";
  body?: unknown;
  token?: string;
  profileId?: string;
  signal?: AbortSignal;
  cache?: RequestCache;
};

type BootPrefetch = {
  take?: (path: string, token?: string, profileId?: string) => Promise<Response> | null;
};

declare global {
  interface Window {
    __hiliBoot?: BootPrefetch;
  }
}

export async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  if (opts.body !== undefined) headers["Content-Type"] = "application/json";
  if (opts.token) headers.Authorization = `Bearer ${opts.token}`;
  if (opts.profileId) headers["X-Profile-Id"] = opts.profileId;

  const method = opts.method ?? "GET";
  const preloaded =
    method === "GET" && opts.body === undefined && opts.cache === undefined && typeof window !== "undefined"
      ? window.__hiliBoot?.take?.(path, opts.token ?? "", opts.profileId ?? "") ?? null
      : null;
  const res = await (preloaded ??
    fetch(path, {
      method,
      headers,
      body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
      signal: opts.signal,
      cache: opts.cache,
    }));

  if (res.status === 204) return undefined as T;

  const text = await res.text();
  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      throw new ApiError(res.status, "bad_response", "服务器返回了无法解析的内容");
    }
  }

  if (!res.ok) {
    if (res.status === 401 && opts.token && typeof window !== "undefined") {
      window.dispatchEvent(new CustomEvent("hili:unauthorized", { detail: { token: opts.token } }));
    }
    const payload = data as { error?: { code?: string; message?: string } } | null;
    throw new ApiError(
      res.status,
      payload?.error?.code ?? "error",
      payload?.error?.message ?? "请求失败",
    );
  }
  return data as T;
}

export const storage = {
  sessions: "hili.sessions.v1",
  currentUid: "hili.current_uid.v1",
  profiles: "hili.profiles.v1",
};

export type Video = {
  id: number;
  uploader_uid: number;
  content_type: "video" | "text" | "image_text";
  title: string;
  cover_url: string | null;
  description: string | null;
  author_name: string | null;
  tags?: string[];
  source_platform: string | null;
  source_video_id: string | null;
  source_url: string | null;
  source_title: string | null;
  source_cover_url: string | null;
  source_author_name: string | null;
  source_description: string | null;
  duration_seconds: number;
  publish_at: string | null;
  created_at: string;
};

export type SourceStats = {
  view: number | null;
  like: number | null;
  comment: number | null;
  share: number | null;
  favorite: number | null;
  coin: number | null;
};

export type LocalStats = {
  likes: number;
  comments: number;
  favorites: number;
  coins: number;
  shares: number;
  views: number;
};

export type VideoDetail = {
  video: Video;
  source: {
    stats: SourceStats | null;
    fetched_at: string;
    status: string;
    author_avatar?: string;
    author_bio?: string;
    music_url?: string;
  };
  local: LocalStats;
  combined: LocalStats;
  streams: {
    quality: string;
    mode: "dash" | "direct" | "hls";
    available: boolean;
    has_audio: boolean;
    height?: number;
    width?: number;
    bandwidth?: number;
  }[];
  body_html?: string;
  image_count?: number;
  alternate_sources?: AlternateSource[];
};

export type AlternateSource = {
  id: number;
  platform: string;
  video_id: string;
  source_url: string;
};

export type FeedVideo = {
  id: number;
  content_type: "video" | "text" | "image_text";
  title: string;
  cover_url: string | null;
  description: string | null;
  author_name: string | null;
  source_platform: string | null;
  duration_seconds: number;
  views: number;
  created_at: string;
};

export type ViewerState = {
  liked: boolean;
  favorited: boolean;
  coins: number;
};

export type Comment = {
  id: number;
  parent_id: number | null;
  content: string;
  author_uid: number;
  author_name: string;
  author_location: string | null;
  author_ip_location: string | null;
  is_mine: boolean;
  likes: number;
  liked: boolean;
  created_at: string;
};


export type PublicUser = {
  uid: number;
  username: string;
  avatar_url: string | null;
  bio: string | null;
  space_settings: Record<string, unknown>;
  location_city: string | null;
  ip_location: string | null;
  created_at: string;
};

export type UserSpace = {
  user: PublicUser;
  videos: FeedVideo[];
  video_count: number;
  followers: number;
  following: number;
  is_following: boolean;
  has_custom_space: boolean;
};

export type PreviewStream = {
  quality: string;
  mode: "dash" | "direct" | "hls";
  height?: number;
  width?: number;
  bandwidth?: number;
  has_audio: boolean;
};

export type SourcePreview = {
  platform: string;
  video_id: string;
  source_url: string;
  title: string;
  description: string;
  cover_url: string;
  author_name: string;
  author_avatar: string;
  author_bio: string;
  duration_seconds: number;
  stats: SourceStats;
  streams: PreviewStream[];
  expires_at: string;
  parse_id: string;
};

export type Danmaku = {
  id: number;
  time_seconds: number;
  content: string;
  color: string;
  mode: "scroll" | "top" | "bottom";
  created_at: string;
  source?: boolean;
};

export type SourceComment = {
  id: number;
  author: string;
  avatar: string;
  content: string;
  likes: number;
  created_at: string;
};

export type SourceDanmaku = {
  time_seconds: number;
  mode: "scroll" | "top" | "bottom";
  color: string;
  content: string;
};

export type AdminUser = {
  uid: number;
  username: string;
  email: string | null;
  email_verified_at: string | null;
  is_admin: boolean;
  disabled_at: string | null;
  video_count: number;
  profile_count: number;
  created_at: string;
};

export type AdminVideo = {
  id: number;
  title: string;
  uploader_uid: number;
  uploader_name: string;
  visibility: "public" | "unlisted" | "private";
  source_platform: string | null;
  views: number;
  created_at: string;
};

export type AdminComment = {
  id: number;
  video_id: number;
  video_title: string;
  author_uid: number;
  author_name: string;
  content: string;
  created_at: string;
};

export type ContinueItem = FeedVideo & {
  position_seconds: number;
  progress: number;
  updated_at: string;
};


export type FollowUser = {
  uid: number;
  username: string;
  avatar_url: string | null;
  bio: string | null;
  is_following: boolean;
  followed_at: string;
};

export type RankItem = FeedVideo & {
  stats: LocalStats;
  local_heat: number;
  total_heat: number;
};

export type Emoji = {
  id: number;
  name: string;
  url: string;
  is_public: boolean;
  is_mine: boolean;
  created_at: string;
};

export type StatDay = {
  date: string;
  views: number;
  likes: number;
  comments: number;
  favorites: number;
  coins: number;
  shares: number;
};

export type VideoStats = {
  video: {
    id: number;
    content_type: "video" | "text" | "image_text";
    title: string;
    cover_url: string | null;
    image_count?: number;
  };
  totals: LocalStats;
  days: StatDay[];
};

export type ConversationSummary = {
  uid: number;
  username: string;
  avatar_url: string | null;
  last_message: string;
  unread: number;
  updated_at: string;
};

export type DirectMessage = {
  id: number;
  mine: boolean;
  body: string;
  created_at: string;
};

export type MessageThread = {
  user: {
    uid: number;
    username: string;
    avatar_url: string | null;
  };
  messages: DirectMessage[];
};

export type AppNotification = {
  id: number;
  kind: "reply" | "comment" | "follow" | "like" | "trigger" | "publish" | "message";
  read: boolean;
  created_at: string;
  comment_id: number | null;
  actor: {
    uid: number;
    username: string;
    avatar_url: string | null;
  };
  video: {
    id: number;
    title: string;
    cover_url: string | null;
  } | null;
};

export type AdminBlocked = {
  video_id: number;
  title: string;
  uploader_uid: number;
  source_platform: string;
  blocked: number;
  streams: number;
  last_refreshed: string | null;
};

export type LibraryItem = FeedVideo & {
  saved_at: string;
  group_id: number | null;
};

export type InteractionGroup = {
  id: number;
  group_type: "favorite" | "follow" | "fan";
  name: string;
  count: number;
};

export type TagCount = {
  tag: string;
  count: number;
};

export type Suggestion = {
  id: number;
  title: string;
};

export type ParseFailure = {
  host: string;
  error_code: string;
  count: number;
  last_seen: string;
};
export type AdminReport = {
  id: number;
  reporter_uid: number;
  reporter_name: string;
  target_type: "video" | "comment" | "danmaku" | "user";
  target_id: number;
  target_label: string;
  target_video_id?: number;
  reason: string;
  status: "open" | "resolved" | "dismissed";
  created_at: string;
};
