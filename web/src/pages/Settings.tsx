import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { Link, useLocation } from "react-router-dom";
import {
  AlertTriangle,
  ArrowUpRight,
  Check,
  Lock,
  Plus,
  RefreshCw,
  Search,
  Trash2,
  X,
} from "lucide-react";
import {
  ApiError,
  request,
  type Account,
  type APIKeyInfo,
  type Emoji,
  type InteractionGroup,
  type LoginSession,
  type LogEntry,
  type Profile,
  type TriggerRule,
} from "../lib/api";
import { useSession } from "../lib/session";
import { CopyButton, ErrorLine, Modal, PasswordInput, useToast } from "../components/ui";
import { InlineError } from "../components/Feedback";
import { SpaceThemePicker } from "../components/SpaceThemePicker";
import {
  backgroundStyle,
  isSpaceImageBackground,
  isValidSpaceBackground,
  normalizePickerColor,
  validateSpaceCss,
} from "../lib/spaceThemes";
import { formatDate } from "../lib/format";
import { useDocumentTitle } from "../lib/title";
import { handleTabListKeys } from "../lib/tabs";

const sections = [
  ["account", "账号"],
  ["space", "空间"],
  ["emoji", "表情"],
  ["profiles", "画像"],
  ["api", "API"],
  ["groups", "分组"],
  ["triggers", "触发"],
  ["playback", "播放"],
  ["privacy", "隐私"],
  ["logs", "日志"],
] as const;

type SectionId = (typeof sections)[number][0];

const actionGroups: { label: string; actions: [string, string][] }[] = [
  {
    label: "账号与安全",
    actions: [
      ["account.register", "注册"],
      ["account.login", "登录"],
      ["account.username_change", "修改账号名"],
      ["account.password_change", "修改密码"],
      ["account.email_change", "修改邮箱"],
      ["account.verify_email", "验证邮箱"],
      ["account.password_reset_request", "申请重置密码"],
      ["account.reset_password", "重置密码"],
      ["account.session_revoke", "撤销登录设备"],
      ["account.session_revoke_others", "退出其他设备"],
      ["account.settings_change", "修改设置"],
      ["account.location", "修改位置"],
      ["account.space_change", "编辑空间"],
      ["apikey.issue", "生成密钥"],
      ["apikey.delete", "删除密钥"],
      ["apikey.note", "备注密钥"],
      ["profile.create", "新建画像"],
      ["profile.rename", "重命名画像"],
      ["profile.delete", "删除画像"],
    ],
  },
  {
    label: "内容与互动",
    actions: [
      ["video.publish", "发布视频"],
      ["video.update", "编辑视频信息"],
      ["post.publish", "发布文字或图文"],
      ["post.update", "编辑文字或图文"],
      ["video.reaction", "稿件互动"],
      ["video.not_interested", "标记不感兴趣"],
      ["video.not_interested.clear", "清除不感兴趣"],
      ["video.source_add", "添加备用源"],
      ["video.source_remove", "删除备用源"],
      ["video.stream_refresh", "刷新播放流"],
      ["comment.create", "发表评论"],
      ["comment.delete", "删除评论"],
      ["comment.like", "点赞评论"],
      ["comment.unlike", "取消点赞评论"],
      ["danmaku.send", "发送弹幕"],
      ["message.send", "发送私信"],
      ["watch.remove", "移除观看历史"],
      ["watch.clear", "清空观看历史"],
      ["user.follow", "关注用户"],
      ["user.unfollow", "取消关注"],
      ["group.create", "创建分组"],
      ["group.rename", "重命名分组"],
      ["group.delete", "删除分组"],
      ["favorite.group", "移动收藏分组"],
      ["follow.group", "移动关注分组"],
      ["fan.group", "移动粉丝分组"],
      ["emoji.create", "添加表情"],
      ["emoji.delete", "删除表情"],
      ["report.create", "提交举报"],
      ["trigger.create", "创建触发规则"],
      ["trigger.update", "更新触发规则"],
      ["trigger.delete", "删除触发规则"],
      ["trigger.fire", "触发规则命中"],
    ],
  },
  {
    label: "管理与站点",
    actions: [
      ["setup.complete", "建立站点"],
      ["admin.settings_change", "全站设置"],
      ["admin.user_disable", "封禁账号"],
      ["admin.user_enable", "解封账号"],
      ["admin.user_bulk_disable", "批量封禁账号"],
      ["admin.user_bulk_enable", "批量解封账号"],
      ["admin.video_visibility", "修改稿件可见性"],
      ["admin.video_bulk", "批量处理稿件"],
      ["admin.comment_delete", "删除评论（后台）"],
      ["report.open", "举报待处理"],
      ["report.resolved", "举报已处理"],
      ["report.dismissed", "举报已忽略"],
    ],
  },
];

const actionLabels: Record<string, string> = Object.fromEntries(
  actionGroups.flatMap((group) => group.actions),
);

const targetLabels: Record<string, string> = {
  account: "账号",
  video: "稿件",
  comment: "评论",
  user: "用户",
  danmaku: "弹幕",
  emoji: "表情",
  group: "分组",
  trigger_rule: "触发规则",
  profile: "画像",
  session: "设备",
  report: "举报",
  site: "站点",
};

function sessionLabel(ua: string) {
  if (!ua) return "未知设备";
  if (/Edg\//.test(ua)) return "Edge";
  if (/Chrome\//.test(ua) && !/Chromium/.test(ua)) return "Chrome";
  if (/Firefox\//.test(ua)) return "Firefox";
  if (/Safari\//.test(ua) && !/Chrome/.test(ua)) return "Safari";
  if (/curl/i.test(ua)) return "curl";
  return ua.slice(0, 40);
}

function SpaceBackgroundControl({
  label,
  ariaLabel,
  value,
  placeholder,
  onChange,
}: {
  label: string;
  ariaLabel: string;
  value: string;
  placeholder: string;
  onChange: (value: string) => void;
}) {
  const trimmed = value.trim();
  const invalid = !isValidSpaceBackground(trimmed);
  const image = isSpaceImageBackground(trimmed);
  return (
    <div className="bg-setting-field" data-invalid={invalid ? "true" : undefined}>
      <div className="bg-input-row">
        {image ? (
          <span className="bg-current" style={backgroundStyle(trimmed)} aria-hidden="true" />
        ) : (
          <label
            className="bg-current bg-color-pick"
            style={trimmed && !invalid ? backgroundStyle(trimmed) : undefined}
            title={`${label}：点击取色`}
          >
            <input
              type="color"
              value={normalizePickerColor(trimmed)}
              onChange={(e) => onChange(e.target.value)}
              aria-label={`${ariaLabel}取色`}
            />
          </label>
        )}
        <input
          className="input"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          placeholder={placeholder}
          aria-label={ariaLabel}
          aria-invalid={invalid ? true : undefined}
        />
      </div>
      {invalid && (
        <span className="bg-invalid" role="alert">
          格式不支持：用 #色值、rgb()/hsl() 或 http(s) 图片链接
        </span>
      )}
    </div>
  );
}


type SettingEntry = {
  key: string;
  section: SectionId;
  sectionLabel: string;
  label: string;
  detail: string;
  keywords: string;
  isSection: boolean;
  target: HTMLElement;
};

function normalizeSearchText(value: string) {
  return value.replace(/\s+/g, " ").trim();
}

function linesFromSetting(value: unknown) {
  return Array.isArray(value)
    ? value.filter((item): item is string => typeof item === "string").join("\n")
    : "";
}

function normalizedLines(value: string) {
  return value
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .join("\n");
}

function collectSettingEntries(root: HTMLElement | null): SettingEntry[] {
  if (!root) return [];
  const entries: SettingEntry[] = [];
  for (const [id, sectionLabel] of sections) {
    const section = root.querySelector<HTMLElement>(`.setting-section#${id}`);
    if (!section) continue;
    const header = section.querySelector("header");
    const title = header?.querySelector<HTMLElement>("h2");
    const detail = normalizeSearchText(header?.querySelector("p")?.textContent ?? "");
    entries.push({
      key: `section-${id}`,
      section: id,
      sectionLabel,
      label: sectionLabel,
      detail,
      keywords: `${sectionLabel} ${detail}`,
      isSection: true,
      target: title ?? section,
    });
    section.querySelectorAll<HTMLElement>(".setting-row").forEach((row, index) => {
      const label = normalizeSearchText(row.querySelector(".label")?.textContent ?? "");
      if (!label) return;
      const detail = normalizeSearchText(row.querySelector(".desc")?.textContent ?? "");
      const actions = Array.from(row.querySelectorAll("button"))
        .map((button) => normalizeSearchText(button.textContent ?? ""))
        .filter(Boolean)
        .join(" ");
      entries.push({
        key: `row-${id}-${index}`,
        section: id,
        sectionLabel,
        label,
        detail,
        keywords: `${label} ${detail} ${actions} ${sectionLabel}`,
        isSection: false,
        target: row,
      });
    });
  }
  return entries;
}

function filterSettingEntries(entries: SettingEntry[], raw: string): SettingEntry[] {
  const tokens = raw.trim().toLowerCase().split(/\s+/).filter(Boolean);
  if (tokens.length === 0) return [];
  const phrase = tokens.join(" ");
  return entries
    .map((entry, order) => ({
      entry,
      order,
      score: (() => {
        const label = entry.label.toLowerCase();
        const section = entry.sectionLabel.toLowerCase();
        const haystack = `${label} ${section} ${entry.detail.toLowerCase()} ${entry.keywords.toLowerCase()}`;
        if (!tokens.every((token) => haystack.includes(token))) return -1;
        if (label === phrase) return 0;
        if (label.startsWith(phrase)) return 1;
        if (label.includes(phrase)) return 2;
        if (section === phrase) return 3;
        if (entry.isSection) return 4;
        if (section.startsWith(phrase)) return 5;
        if (section.includes(phrase)) return 6;
        return 7;
      })(),
    }))
    .filter((item) => item.score >= 0)
    .sort((a, b) => a.score - b.score || a.order - b.order)
    .map((item) => item.entry);
}

export default function Settings() {
  const {
    current,
    profileId,
    site,
    sessions,
    logout,
    switchAccount,
    selectProfile,
    setAccount,
    setProfiles,
    setToken,
    refresh,
  } = useSession();
  const toast = useToast();
  const location = useLocation();
  useDocumentTitle("设置");

  const initialAccount = current?.account;
  const initialGlobal = (initialAccount?.global_settings ?? {}) as Record<string, unknown>;
  const initialSpace = (initialAccount?.space_settings ?? {}) as Record<string, unknown>;
  const [active, setActive] = useState<SectionId>("account");
  const settingsIndexRef = useRef<HTMLElement>(null);
  const settingsRootRef = useRef<HTMLDivElement>(null);
  const settingsSearchRef = useRef<HTMLDivElement>(null);
  const settingsInputRef = useRef<HTMLInputElement>(null);
  const hitElRef = useRef<HTMLElement | null>(null);
  const hitTimer = useRef<number | null>(null);
  const activeLock = useRef(0);
  const [settingQuery, setSettingQuery] = useState("");
  const [settingResults, setSettingResults] = useState<SettingEntry[]>([]);
  const [settingOpen, setSettingOpen] = useState(false);
  const [settingIndex, setSettingIndex] = useState(-1);
  const [settingNote, setSettingNote] = useState("");
  const [username, setUsername] = useState(current?.account.username ?? "");
  const [savingName, setSavingName] = useState(false);
  const [nameError, setNameError] = useState("");

  const [passwordOpen, setPasswordOpen] = useState(false);
  const [oldPassword, setOldPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [passwordError, setPasswordError] = useState("");
  const [savingPassword, setSavingPassword] = useState(false);

  const [profileModal, setProfileModal] = useState<
    { mode: "create" } | { mode: "rename"; profile: Profile } | null
  >(null);
  const [profileName, setProfileName] = useState("");
  const [profileError, setProfileError] = useState("");

  const [keys, setKeys] = useState<APIKeyInfo[]>([]);
  const [keysLoading, setKeysLoading] = useState(false);
  const [keysError, setKeysError] = useState("");
  const [notes, setNotes] = useState<Record<number, string>>({});
  const [keyReveal, setKeyReveal] = useState<{ slot: number; key: string } | null>(null);
  const [busySlot, setBusySlot] = useState(0);

  const [logs, setLogs] = useState<LogEntry[]>([]);
  const [logTotal, setLogTotal] = useState(0);
  const [logPage, setLogPage] = useState(1);
  const [logAction, setLogAction] = useState("");
  const [logsBusy, setLogsBusy] = useState(false);
  const [logsError, setLogsError] = useState("");

  const [blacklistUsers, setBlacklistUsers] = useState(() => linesFromSetting(initialGlobal.blacklist_users));
  const [blacklistKeywords, setBlacklistKeywords] = useState(() => linesFromSetting(initialGlobal.blacklist_keywords));
  const [blacklistDomains, setBlacklistDomains] = useState(() => linesFromSetting(initialGlobal.blacklist_domains));
  const [savingBlacklist, setSavingBlacklist] = useState(false);
  const [danmakuBlockWords, setDanmakuBlockWords] = useState(() => linesFromSetting(initialGlobal.danmaku_block_words));
  const [savingDanmakuWords, setSavingDanmakuWords] = useState(false);
  const [avatar, setAvatar] = useState(() => initialAccount?.avatar_url ?? "");
  const [locationCity, setLocationCity] = useState(() => initialAccount?.location_city ?? "");
  const [savingLocation, setSavingLocation] = useState(false);
  const [email, setEmail] = useState(() => initialAccount?.email ?? "");
  const [emailPassword, setEmailPassword] = useState("");
  const [emailError, setEmailError] = useState("");
  const [savingEmail, setSavingEmail] = useState(false);
  const [sendingVerify, setSendingVerify] = useState(false);
  const [loginSessions, setLoginSessions] = useState<LoginSession[]>([]);
  const [sessionsError, setSessionsError] = useState("");
  const [sessionsLoading, setSessionsLoading] = useState(false);
  const [sessionsBusy, setSessionsBusy] = useState(false);
  const [showAllSessions, setShowAllSessions] = useState(false);
  const [triggers, setTriggers] = useState<TriggerRule[]>([]);
  const [triggersLoading, setTriggersLoading] = useState(false);
  const [triggersError, setTriggersError] = useState("");
  const [triggerName, setTriggerName] = useState("");
  const [triggerCondition, setTriggerCondition] = useState('action == "like" && likes >= 0');
  const [triggerAction, setTriggerAction] = useState<"log" | "notify">("log");
  const [triggerError, setTriggerError] = useState("");
  const [triggerBusy, setTriggerBusy] = useState(false);
  const [bio, setBio] = useState(() => initialAccount?.bio ?? "");
  const [upperBg, setUpperBg] = useState(() => (typeof initialSpace.upper_bg === "string" ? initialSpace.upper_bg : ""));
  const [lowerBg, setLowerBg] = useState(() => (typeof initialSpace.lower_bg === "string" ? initialSpace.lower_bg : ""));
  const [overallBg, setOverallBg] = useState(() => (typeof initialSpace.overall_bg === "string" ? initialSpace.overall_bg : ""));
  const [customCss, setCustomCss] = useState(() => (typeof initialSpace.custom_css === "string" ? initialSpace.custom_css : ""));
  const [savingSpace, setSavingSpace] = useState(false);
  const [emojis, setEmojis] = useState<Emoji[]>([]);
  const [emojisLoading, setEmojisLoading] = useState(false);
  const [emojisError, setEmojisError] = useState("");
  const [emojiName, setEmojiName] = useState("");
  const [emojiURL, setEmojiURL] = useState("");
  const [emojiPublic, setEmojiPublic] = useState(true);
  const [emojiBusy, setEmojiBusy] = useState(false);
  const [emojiError, setEmojiError] = useState("");
  const [notInterestedCount, setNotInterestedCount] = useState(0);
  const [notInterestedLoading, setNotInterestedLoading] = useState(false);
  const [notInterestedError, setNotInterestedError] = useState("");
  const [clearingPrefs, setClearingPrefs] = useState(false);
  const [groupType, setGroupType] = useState<"favorite" | "follow" | "fan">("favorite");
  const groupTypeRef = useRef<"favorite" | "follow" | "fan">("favorite");
  const [groups, setGroups] = useState<InteractionGroup[]>([]);
  const [groupsLoading, setGroupsLoading] = useState(false);
  const [groupsError, setGroupsError] = useState("");
  const [groupsRetry, setGroupsRetry] = useState(0);
  const [groupName, setGroupName] = useState("");
  const [groupBusy, setGroupBusy] = useState(false);
  const [groupError, setGroupError] = useState("");
  const [editingGroup, setEditingGroup] = useState<number | null>(null);
  const [editingName, setEditingName] = useState("");
  const [spaceError, setSpaceError] = useState("");
  const opacityTimer = useRef<number | null>(null);
  const spaceUid = useRef<number | null>(null);
  const [pendingGlobal, setPendingGlobal] = useState<Record<string, unknown>>({});
  const patchQueue = useRef<Record<string, unknown>>({});
  const patchPromise = useRef<Promise<boolean> | null>(null);
  const keysRequest = useRef(0);
  const logsRequest = useRef(0);
  const triggersRequest = useRef(0);
  const sessionsRequest = useRef(0);
  const groupsRequest = useRef(0);
  const emojisRequest = useRef(0);
  const notInterestedRequest = useRef(0);
  const patchGeneration = useRef(0);
  const accountUIDRef = useRef(current?.account.uid ?? 0);
  accountUIDRef.current = current?.account.uid ?? 0;
  const profileRef = useRef(profileId);
  profileRef.current = profileId;
  groupTypeRef.current = groupType;
  const sameView = (uid: number, profile: string) =>
    accountUIDRef.current === uid && profileRef.current === profile;

  const global = useMemo(
    () => ({
      ...((current?.account.global_settings ?? {}) as Record<string, unknown>),
      ...pendingGlobal,
    }),
    [current, pendingGlobal],
  );
  const playbackQuality = String(global.player_quality ?? "auto");
  const autoplay = global.player_autoplay !== false;
  const danmakuOn = global.danmaku_enabled !== false;
  const danmakuOpacity = Number(global.danmaku_opacity ?? 0.85);
  const danmakuDensity = Number(global.danmaku_density ?? 1);
  const personalized = global.personalized_feed !== false;
  const [opacityDraft, setOpacityDraft] = useState(danmakuOpacity);

  useEffect(() => {
    setOpacityDraft(danmakuOpacity);
  }, [danmakuOpacity]);

  useEffect(() => {
    return () => {
      if (opacityTimer.current) window.clearTimeout(opacityTimer.current);
    };
  }, []);

  const savedUid = useRef<number | null>(null);

  useEffect(() => {
    if (current) setUsername(current.account.username);
  }, [current?.account.uid, current?.account.username]);

  useEffect(() => {
    if (current) setLocationCity(current.account.location_city ?? "");
  }, [current?.account.uid, current?.account.location_city]);

  useEffect(() => {
    if (current) setEmail(current.account.email ?? "");
  }, [current?.account.uid, current?.account.email]);

  useEffect(() => {
    setEmailPassword("");
    setOldPassword("");
    setNewPassword("");
    setConfirmPassword("");
    setPasswordOpen(false);
    setPasswordError("");
    setNameError("");
    setEmailError("");
    setSpaceError("");
    setPendingGlobal({});
    setKeyReveal(null);
    setBusySlot(0);
    setProfileModal(null);
    setProfileName("");
    setProfileError("");
    setTriggerName("");
    setTriggerError("");
    setTriggerBusy(false);
    setEmojiName("");
    setEmojiURL("");
    setEmojiError("");
    setEmojiBusy(false);
    setEditingGroup(null);
    setEditingName("");
    setGroupBusy(false);
    setGroupError("");
    setSavingName(false);
    setSavingEmail(false);
    setSendingVerify(false);
    setSavingPassword(false);
    setSavingLocation(false);
    setSavingSpace(false);
    setClearingPrefs(false);
    setGroups([]);
    setKeys([]);
    setNotes({});
    setLogs([]);
    setLogTotal(0);
    setLoginSessions([]);
    setShowAllSessions(false);
    setTriggers([]);
    setEmojis([]);
    setEmojisLoading(false);
    setEmojisError("");
    setNotInterestedCount(0);
    setNotInterestedLoading(false);
    setNotInterestedError("");
    setTriggersLoading(false);
    setTriggersError("");
    setGroupsLoading(false);
    setGroupsError("");
    setGroupsRetry(0);
    setKeysLoading(false);
    setKeysError("");
    setLogsError("");
    setSessionsLoading(false);
    patchQueue.current = {};
    patchGeneration.current += 1;
    patchPromise.current = null;
  }, [current?.account.uid]);

  useEffect(() => {
    if (!current || spaceUid.current === current.account.uid) return;
    spaceUid.current = current.account.uid;
    setAvatar(current.account.avatar_url ?? "");
    setBio(current.account.bio ?? "");
    const s = (current.account.space_settings ?? {}) as Record<string, unknown>;
    setUpperBg(typeof s.upper_bg === "string" ? s.upper_bg : "");
    setLowerBg(typeof s.lower_bg === "string" ? s.lower_bg : "");
    setOverallBg(typeof s.overall_bg === "string" ? s.overall_bg : "");
    setCustomCss(typeof s.custom_css === "string" ? s.custom_css : "");
  }, [current]);

  const loadNotInterested = useCallback(async () => {
    if (!current) return;
    const uid = current.account.uid;
    if (!sameView(uid, profileId)) return;
    const requestID = ++notInterestedRequest.current;
    setNotInterestedLoading(true);
    try {
      const data = await request<{ count: number }>("/api/me/not-interested", {
        token: current.token,
        profileId,
      });
      if (!sameView(uid, profileId) || requestID !== notInterestedRequest.current) return;
      setNotInterestedCount(data.count ?? 0);
      setNotInterestedError("");
    } catch (err) {
      if (sameView(uid, profileId) && requestID === notInterestedRequest.current) {
        setNotInterestedError(err instanceof ApiError ? err.message : "读取不感兴趣记录失败");
      }
    } finally {
      if (sameView(uid, profileId) && requestID === notInterestedRequest.current) {
        setNotInterestedLoading(false);
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [current, profileId]);

  useEffect(() => {
    void loadNotInterested();
  }, [loadNotInterested]);

  const loadEmojis = useCallback(async () => {
    if (!current) return;
    const uid = current.account.uid;
    if (!sameView(uid, profileId)) return;
    const requestID = ++emojisRequest.current;
    setEmojisLoading(true);
    try {
      const data = await request<{ items: Emoji[] }>("/api/emojis", {
        token: current.token,
        profileId,
      });
      if (!sameView(uid, profileId) || requestID !== emojisRequest.current) return;
      setEmojis(data.items ?? []);
      setEmojisError("");
    } catch (err) {
      if (sameView(uid, profileId) && requestID === emojisRequest.current) {
        setEmojisError(err instanceof ApiError ? err.message : "读取表情失败");
      }
    } finally {
      if (sameView(uid, profileId) && requestID === emojisRequest.current) {
        setEmojisLoading(false);
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [current, profileId]);

  useEffect(() => {
    void loadEmojis();
  }, [loadEmojis]);

  useEffect(() => {
    if (!current) return;
    const requestID = ++groupsRequest.current;
    const uid = current.account.uid;
    let alive = true;
    setGroupsLoading(true);
    request<{ items: InteractionGroup[] }>(`/api/me/groups?type=${groupType}`, {
      token: current.token,
      profileId,
    })
      .then((data) => {
        if (alive && requestID === groupsRequest.current && sameView(uid, profileId)) {
          setGroups(data.items ?? []);
          setGroupsError("");
        }
      })
      .catch((err) => {
        if (alive && requestID === groupsRequest.current && sameView(uid, profileId)) {
          setGroupsError(err instanceof ApiError ? err.message : "读取分组失败");
        }
      })
      .finally(() => {
        if (alive && requestID === groupsRequest.current && sameView(uid, profileId)) {
          setGroupsLoading(false);
        }
      });
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [current, profileId, groupType, groupsRetry]);

  useEffect(() => {
    if (!current || savedUid.current === current.account.uid) return;
    savedUid.current = current.account.uid;
    const g = current.account.global_settings ?? {};
    setBlacklistUsers(
      Array.isArray(g.blacklist_users) ? (g.blacklist_users as string[]).join("\n") : "",
    );
    setBlacklistKeywords(
      Array.isArray(g.blacklist_keywords) ? (g.blacklist_keywords as string[]).join("\n") : "",
    );
    setBlacklistDomains(
      Array.isArray(g.blacklist_domains) ? (g.blacklist_domains as string[]).join("\n") : "",
    );
    setDanmakuBlockWords(
      Array.isArray(g.danmaku_block_words) ? (g.danmaku_block_words as string[]).join("\n") : "",
    );
  }, [current]);

  useEffect(() => {
    const ids = sections.map(([id]) => id);
    const els = ids
      .map((id) => document.getElementById(id))
      .filter((el): el is HTMLElement => Boolean(el));
    const io = new IntersectionObserver(
      (entries) => {
        if (Date.now() < activeLock.current) return;
        const visible = entries
          .filter((e) => e.isIntersecting)
          .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top);
        if (visible[0]) setActive(visible[0].target.id as SectionId);
      },
      { rootMargin: "-12% 0px -68% 0px", threshold: 0 },
    );
    els.forEach((el) => io.observe(el));
    return () => io.disconnect();
  }, []);

  useEffect(() => {
    const nav = settingsIndexRef.current;
    if (!nav || nav.scrollWidth <= nav.clientWidth) return;
    const btn = nav.querySelector<HTMLButtonElement>(`button[data-section="${active}"]`);
    if (!btn) return;
    const navRect = nav.getBoundingClientRect();
    const btnRect = btn.getBoundingClientRect();
    const delta = btnRect.left - navRect.left - (nav.clientWidth - btnRect.width) / 2;
    const reduce = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;
    nav.scrollTo?.({ left: nav.scrollLeft + delta, behavior: reduce ? "auto" : "smooth" });
  }, [active]);

  useEffect(() => {
    if (!location.hash) return;
    const id = location.hash.slice(1);
    const t = window.setTimeout(() => {
      document.getElementById(id)?.scrollIntoView({ behavior: "smooth", block: "start" });
    }, 60);
    return () => window.clearTimeout(t);
  }, [location.hash]);

  const patchGlobal = useCallback(
    (patch: Record<string, unknown>) => {
      if (!current) return Promise.resolve(false);
      const uid = current.account.uid;
      const token = current.token;
      setPendingGlobal((prev) => ({ ...prev, ...patch }));
      patchQueue.current = { ...patchQueue.current, ...patch };
      if (!patchPromise.current) {
        const generation = ++patchGeneration.current;
        patchPromise.current = (async () => {
          try {
            while (Object.keys(patchQueue.current).length > 0) {
              if (accountUIDRef.current !== uid) return false;
              const body = patchQueue.current;
              patchQueue.current = {};
              const data = await request<{ account: Account }>("/api/me/settings", {
                method: "PATCH",
                token,
                profileId,
                body,
              });
              if (accountUIDRef.current !== uid) return false;
              setPendingGlobal((prev) => {
                const next = { ...prev };
                for (const [key, value] of Object.entries(body)) {
                  if (next[key] === value) delete next[key];
                }
                return next;
              });
              setAccount(data.account);
            }
            return true;
          } catch (err) {
            if (accountUIDRef.current !== uid) return false;
            patchQueue.current = {};
            setPendingGlobal({});
            toast.showError(err instanceof ApiError ? err.message : "保存失败");
            void refresh();
            return false;
          } finally {
            if (patchGeneration.current === generation) patchPromise.current = null;
          }
        })();
      }
      return patchPromise.current;
    },
    [current, profileId, refresh, setAccount, toast],
  );

  const loadKeys = useCallback(async () => {
    if (!current) return;
    const uid = current.account.uid;
    if (!sameView(uid, profileId)) return;
    const requestID = ++keysRequest.current;
    setKeysLoading(true);
    try {
      const data = await request<{ keys: APIKeyInfo[] }>("/api/me/keys", {
        token: current.token,
        profileId,
      });
      if (!sameView(uid, profileId) || requestID !== keysRequest.current) return;
      setKeys(data.keys);
      const next: Record<number, string> = {};
      data.keys.forEach((k) => {
        next[k.slot] = k.note ?? "";
      });
      setNotes(next);
      setKeysError("");
    } catch (err) {
      if (sameView(uid, profileId) && requestID === keysRequest.current) {
        setKeysError(err instanceof ApiError ? err.message : "读取密钥失败");
      }
    } finally {
      if (sameView(uid, profileId) && requestID === keysRequest.current) {
        setKeysLoading(false);
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [current, profileId]);

  useEffect(() => {
    loadKeys();
  }, [loadKeys]);

  const loadLogs = useCallback(
    async (page = 1, action = "") => {
      if (!current) return;
      const uid = current.account.uid;
      if (!sameView(uid, profileId)) return;
      const requestID = ++logsRequest.current;
      setLogsBusy(true);
      try {
        const query = new URLSearchParams({
          page: String(page),
          page_size: "20",
          action,
        });
        const data = await request<{ logs: LogEntry[]; total: number }>(
          `/api/logs?${query}`,
          { token: current.token, profileId },
        );
        if (!sameView(uid, profileId) || requestID !== logsRequest.current) return;
        setLogs(data.logs);
        setLogTotal(data.total);
        setLogPage(page);
        setLogsError("");
      } catch (err) {
        if (sameView(uid, profileId) && requestID === logsRequest.current) {
          setLogsError(err instanceof ApiError ? err.message : "读取日志失败");
        }
      } finally {
        if (sameView(uid, profileId) && requestID === logsRequest.current) {
          setLogsBusy(false);
        }
      }
    },
    [current, profileId],
  );

  useEffect(() => {
    loadLogs(1, "");
  }, [loadLogs]);

  const loadTriggers = useCallback(async () => {
    if (!current) return;
    const uid = current.account.uid;
    if (!sameView(uid, profileId)) return;
    const requestID = ++triggersRequest.current;
    setTriggersLoading(true);
    try {
      const data = await request<{ items: TriggerRule[] }>("/api/me/triggers", {
        token: current.token,
        profileId,
      });
      if (!sameView(uid, profileId) || requestID !== triggersRequest.current) return;
      setTriggers(data.items ?? []);
      setTriggersError("");
    } catch (err) {
      if (sameView(uid, profileId) && requestID === triggersRequest.current) {
        setTriggersError(err instanceof ApiError ? err.message : "读取触发规则失败");
      }
    } finally {
      if (sameView(uid, profileId) && requestID === triggersRequest.current) {
        setTriggersLoading(false);
      }
    }
  }, [current, profileId]);

  useEffect(() => {
    loadTriggers();
  }, [loadTriggers]);

  const loadLoginSessions = useCallback(async () => {
    if (!current) return;
    const uid = current.account.uid;
    if (!sameView(uid, profileId)) return;
    const requestID = ++sessionsRequest.current;
    setSessionsLoading(true);
    try {
      const data = await request<{ items: LoginSession[] }>("/api/me/sessions", {
        token: current.token,
        profileId,
      });
      if (!sameView(uid, profileId) || requestID !== sessionsRequest.current) return;
      setLoginSessions(data.items ?? []);
      setSessionsError("");
    } catch (err) {
      if (sameView(uid, profileId) && requestID === sessionsRequest.current) {
        setSessionsError(err instanceof ApiError ? err.message : "读取登录设备失败");
      }
    } finally {
      if (sameView(uid, profileId) && requestID === sessionsRequest.current) {
        setSessionsLoading(false);
      }
    }
  }, [current, profileId]);

  useEffect(() => {
    loadLoginSessions();
  }, [loadLoginSessions]);

  const dirtyAccount = current?.account;
  const savedGlobal = (dirtyAccount?.global_settings ?? {}) as Record<string, unknown>;
  const savedSpace = (dirtyAccount?.space_settings ?? {}) as Record<string, unknown>;
  const usernameDirty = Boolean(dirtyAccount) && username.trim() !== (dirtyAccount?.username ?? "");
  const emailDirty =
    Boolean(dirtyAccount) &&
    (email.trim() !== (dirtyAccount?.email ?? "") || emailPassword.length > 0);
  const locationDirty =
    Boolean(dirtyAccount) && locationCity.trim() !== (dirtyAccount?.location_city ?? "");
  const savedSpaceText = (key: string) => (typeof savedSpace[key] === "string" ? (savedSpace[key] as string) : "");
  const spaceDirty =
    Boolean(dirtyAccount) &&
    (avatar.trim() !== (dirtyAccount?.avatar_url ?? "") ||
      bio.trim() !== (dirtyAccount?.bio ?? "") ||
      upperBg.trim() !== savedSpaceText("upper_bg") ||
      lowerBg.trim() !== savedSpaceText("lower_bg") ||
      overallBg.trim() !== savedSpaceText("overall_bg") ||
      customCss.trim() !== savedSpaceText("custom_css"));
  const blacklistDirty =
    Boolean(dirtyAccount) &&
    (normalizedLines(blacklistUsers) !== normalizedLines(linesFromSetting(savedGlobal.blacklist_users)) ||
      normalizedLines(blacklistKeywords) !== normalizedLines(linesFromSetting(savedGlobal.blacklist_keywords)) ||
      normalizedLines(blacklistDomains) !== normalizedLines(linesFromSetting(savedGlobal.blacklist_domains)));
  const danmakuWordsDirty =
    Boolean(dirtyAccount) &&
    normalizedLines(danmakuBlockWords) !== normalizedLines(linesFromSetting(savedGlobal.danmaku_block_words));
  const hasUnsavedSettings =
    usernameDirty || emailDirty || locationDirty || spaceDirty || blacklistDirty || danmakuWordsDirty;

  useEffect(() => {
    if (!hasUnsavedSettings) return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [hasUnsavedSettings]);

  if (!current) return null;
  const account = current.account;
  const authToken = current.token;
  const defaultProfileID = current.default_profile_id;
  const profileList = current.profiles;

  async function saveUsername(e: FormEvent) {
    e.preventDefault();
    if (!usernameDirty) return;
    const uid = account.uid;
    setNameError("");
    setSavingName(true);
    try {
      const data = await request<{ account: Account }>("/api/me/username", {
        method: "PATCH",
        token: authToken,
        profileId,
        body: { username: username.trim() },
      });
      if (!sameView(uid, profileId)) return;
      setAccount(data.account);
      setUsername(data.account.username);
      toast.show("账号名已更新");
    } catch (err) {
      if (sameView(uid, profileId)) {
        setNameError(err instanceof ApiError ? err.message : "改名失败");
      }
    } finally {
      setSavingName(false);
    }
  }

  async function saveEmail(e: FormEvent) {
    e.preventDefault();
    if (!emailDirty) return;
    const uid = account.uid;
    setEmailError("");
    if (!email.trim() || !emailPassword) {
      setEmailError("填写邮箱和当前密码");
      return;
    }
    setSavingEmail(true);
    try {
      const data = await request<{ account: Account }>("/api/me/email", {
        method: "PATCH",
        token: authToken,
        profileId,
        body: { email: email.trim(), password: emailPassword },
      });
      if (!sameView(uid, profileId)) return;
      setAccount(data.account);
      setEmail(data.account.email ?? "");
      setEmailPassword("");
      toast.show(
        site?.email_verification_enabled ? "邮箱已更新，验证邮件已发出" : "邮箱已更新",
      );
    } catch (err) {
      if (sameView(uid, profileId)) {
        setEmailError(err instanceof ApiError ? err.message : "保存邮箱失败");
      }
    } finally {
      setSavingEmail(false);
    }
  }

  function resetEmailForm() {
    setEmail(account.email ?? "");
    setEmailPassword("");
    setEmailError("");
  }

  function resetLocationForm() {
    setLocationCity(account.location_city ?? "");
  }

  function resetSpaceForm() {
    setAvatar(account.avatar_url ?? "");
    setBio(account.bio ?? "");
    const saved = (account.space_settings ?? {}) as Record<string, unknown>;
    setUpperBg(typeof saved.upper_bg === "string" ? saved.upper_bg : "");
    setLowerBg(typeof saved.lower_bg === "string" ? saved.lower_bg : "");
    setOverallBg(typeof saved.overall_bg === "string" ? saved.overall_bg : "");
    setCustomCss(typeof saved.custom_css === "string" ? saved.custom_css : "");
    setSpaceError("");
  }

  function resetBlacklistForm() {
    const saved = (account.global_settings ?? {}) as Record<string, unknown>;
    setBlacklistUsers(linesFromSetting(saved.blacklist_users));
    setBlacklistKeywords(linesFromSetting(saved.blacklist_keywords));
    setBlacklistDomains(linesFromSetting(saved.blacklist_domains));
  }

  function resetDanmakuWords() {
    const saved = (account.global_settings ?? {}) as Record<string, unknown>;
    setDanmakuBlockWords(linesFromSetting(saved.danmaku_block_words));
  }

  async function resendVerification() {
    const uid = account.uid;
    setSendingVerify(true);
    try {
      await request("/api/me/verify-email/resend", {
        method: "POST",
        token: authToken,
        profileId,
      });
      if (sameView(uid, profileId)) toast.show("验证邮件已发出，请检查收件箱");
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "发送失败");
      }
    } finally {
      setSendingVerify(false);
    }
  }

  async function revokeDevice(id: string, isCurrent: boolean) {
    if (!window.confirm(isCurrent ? "退出当前设备？需要重新登录。" : "撤销这个设备的登录？")) return;
    const uid = account.uid;
    setSessionsBusy(true);
    try {
      await request(`/api/me/sessions/${id}`, {
        method: "DELETE",
        token: authToken,
        profileId,
      });
      if (!sameView(uid, profileId)) return;
      if (isCurrent) logout(false);
      else {
        toast.show("已撤销该设备");
        await loadLoginSessions();
      }
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "撤销失败");
      }
    } finally {
      setSessionsBusy(false);
    }
  }

  async function revokeOtherDevices() {
    if (!window.confirm("退出其他所有已登录设备？")) return;
    const uid = account.uid;
    setSessionsBusy(true);
    try {
      const data = await request<{ revoked: number }>("/api/me/sessions", {
        method: "DELETE",
        token: authToken,
        profileId,
      });
      if (!sameView(uid, profileId)) return;
      toast.show(`已退出 ${data.revoked ?? 0} 个设备`);
      await loadLoginSessions();
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "操作失败");
      }
    } finally {
      setSessionsBusy(false);
    }
  }

  async function createTrigger(e: FormEvent) {
    e.preventDefault();
    const uid = account.uid;
    setTriggerError("");
    if (!triggerName.trim() || !triggerCondition.trim()) {
      setTriggerError("填规则名和条件");
      return;
    }
    setTriggerBusy(true);
    try {
      const data = await request<{ rule: TriggerRule }>("/api/me/triggers", {
        method: "POST",
        token: authToken,
        profileId,
        body: {
          name: triggerName.trim(),
          condition: triggerCondition.trim(),
          action: triggerAction,
          enabled: true,
        },
      });
      if (!sameView(uid, profileId)) return;
      setTriggers((prev) => [data.rule, ...prev]);
      setTriggerName("");
      toast.show("规则已创建");
    } catch (err) {
      if (sameView(uid, profileId)) {
        setTriggerError(err instanceof ApiError ? err.message : "创建失败");
      }
    } finally {
      setTriggerBusy(false);
    }
  }

  async function toggleTrigger(rule: TriggerRule) {
    const uid = account.uid;
    try {
      const data = await request<{ rule: TriggerRule }>(`/api/me/triggers/${rule.id}`, {
        method: "PATCH",
        token: authToken,
        profileId,
        body: {
          name: rule.name,
          condition: rule.condition,
          action: rule.action,
          action_config: rule.action_config,
          enabled: !rule.enabled,
          video_id: rule.video_id,
        },
      });
      if (!sameView(uid, profileId)) return;
      setTriggers((prev) => prev.map((item) => (item.id === rule.id ? data.rule : item)));
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "更新失败");
      }
    }
  }

  async function deleteTrigger(id: number) {
    if (!window.confirm("删除这条触发规则？")) return;
    const uid = account.uid;
    try {
      await request(`/api/me/triggers/${id}`, {
        method: "DELETE",
        token: authToken,
        profileId,
      });
      if (!sameView(uid, profileId)) return;
      setTriggers((prev) => prev.filter((item) => item.id !== id));
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "删除失败");
      }
    }
  }

  async function savePassword(e: FormEvent) {
    e.preventDefault();
    const uid = account.uid;
    setPasswordError("");
    if (newPassword !== confirmPassword) {
      setPasswordError("两次输入的新密码不一样");
      return;
    }
    setSavingPassword(true);
    try {
      const data = await request<{ token: string; session_id: string }>("/api/me/password", {
        method: "POST",
        token: authToken,
        profileId,
        body: { old_password: oldPassword, new_password: newPassword },
      });
      if (!sameView(uid, profileId)) return;
      setToken(data.token, data.session_id);
      setPasswordOpen(false);
      setOldPassword("");
      setNewPassword("");
      setConfirmPassword("");
      toast.show("密码已更新，其他设备上的登录已失效");
    } catch (err) {
      if (sameView(uid, profileId)) {
        setPasswordError(err instanceof ApiError ? err.message : "密码修改失败");
      }
    } finally {
      setSavingPassword(false);
    }
  }

  async function refreshProfiles(uid = account.uid, profile = profileId) {
    const data = await request<{ profiles: Profile[] }>("/api/profiles", {
      token: authToken,
      profileId: profile,
    });
    if (!sameView(uid, profile)) return;
    setProfiles(data.profiles);
  }

  async function submitProfile(e: FormEvent) {
    e.preventDefault();
    const uid = account.uid;
    const modal = profileModal;
    setProfileError("");
    if (!modal) return;
    try {
      if (modal.mode === "create") {
        await request("/api/profiles", {
          method: "POST",
          token: authToken,
          profileId,
          body: { name: profileName.trim() },
        });
      } else {
        await request(`/api/profiles/${modal.profile.id}`, {
          method: "PATCH",
          token: authToken,
          profileId,
          body: { name: profileName.trim() },
        });
      }
      if (!sameView(uid, profileId)) return;
      await refreshProfiles(uid, profileId);
      if (!sameView(uid, profileId)) return;
      setProfileModal(null);
      setProfileName("");
      toast.show(modal.mode === "create" ? "画像已建立" : "画像已重命名");
    } catch (err) {
      if (sameView(uid, profileId)) {
        setProfileError(err instanceof ApiError ? err.message : "操作失败");
      }
    }
  }

  async function removeProfile(p: Profile) {
    if (!window.confirm(`删除画像“${p.name}”？该画像下的互动不会回到默认画像。`)) return;
    const uid = account.uid;
    try {
      await request(`/api/profiles/${p.id}`, {
        method: "DELETE",
        token: authToken,
        profileId,
      });
      if (!sameView(uid, profileId)) return;
      await refreshProfiles(uid, profileId);
      if (!sameView(uid, profileId)) return;
      if (profileId === p.id) selectProfile(defaultProfileID);
      toast.show("画像已删除");
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "删除失败");
      }
    }
  }

  async function issueKey(slot: number) {
    if (!window.confirm(`生成第 ${slot} 把密钥？旧的会立即失效，新密钥只显示一次。`)) return;
    const uid = account.uid;
    setBusySlot(slot);
    try {
      const data = await request<{ slot: number; key: string }>(`/api/me/keys/${slot}`, {
        method: "POST",
        token: authToken,
        profileId,
      });
      if (!sameView(uid, profileId)) return;
      setKeyReveal(data);
      await loadKeys();
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "生成失败");
      }
    } finally {
      setBusySlot(0);
    }
  }

  async function deleteKey(slot: number) {
    if (!window.confirm(`删除第 ${slot} 把密钥？删除后立刻失效。`)) return;
    const uid = account.uid;
    setBusySlot(slot);
    try {
      await request(`/api/me/keys/${slot}`, {
        method: "DELETE",
        token: authToken,
        profileId,
      });
      if (!sameView(uid, profileId)) return;
      await loadKeys();
      if (!sameView(uid, profileId)) return;
      toast.show("密钥已删除");
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "删除失败");
      }
    } finally {
      setBusySlot(0);
    }
  }

  async function saveNote(slot: number) {
    const uid = account.uid;
    try {
      await request(`/api/me/keys/${slot}`, {
        method: "PATCH",
        token: authToken,
        profileId,
        body: { note: notes[slot] ?? "" },
      });
      if (!sameView(uid, profileId)) return;
      await loadKeys();
      if (!sameView(uid, profileId)) return;
      toast.show("备注已保存");
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "备注保存失败");
      }
    }
  }


  async function saveLocation(e: FormEvent) {
    e.preventDefault();
    if (!current || !locationDirty) return;
    const uid = current.account.uid;
    setSavingLocation(true);
    try {
      const data = await request<{ account: Account }>("/api/me/location", {
        method: "PATCH",
        token: current.token,
        profileId,
        body: { city: locationCity.trim() },
      });
      if (!sameView(uid, profileId)) return;
      setAccount(data.account);
      setLocationCity(data.account.location_city ?? "");
      toast.show("位置已保存");
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "保存失败");
      }
    } finally {
      setSavingLocation(false);
    }
  }

  async function saveSpace(e: FormEvent) {
    e.preventDefault();
    if (
      !isValidSpaceBackground(upperBg) ||
      !isValidSpaceBackground(lowerBg) ||
      !isValidSpaceBackground(overallBg)
    ) {
      setSpaceError("背景格式不支持：用 #色值、rgb()/hsl() 或 http(s) 图片链接");
      return;
    }
    if (customCssError) {
      setSpaceError(customCssError);
      return;
    }
    if (!spaceDirty) return;
    const uid = account.uid;
    setSpaceError("");
    setSavingSpace(true);
    try {
      const data = await request<{ account: Account }>("/api/me/space", {
        method: "PATCH",
        token: authToken,
        profileId,
        body: {
          avatar_url: avatar.trim(),
          bio: bio.trim(),
          space_settings: {
            upper_bg: upperBg.trim(),
            lower_bg: lowerBg.trim(),
            overall_bg: overallBg.trim(),
            custom_css: customCss.trim(),
          },
        },
      });
      if (!sameView(uid, profileId)) return;
      setAccount(data.account);
      setAvatar(data.account.avatar_url ?? "");
      setBio(data.account.bio ?? "");
      const saved = (data.account.space_settings ?? {}) as Record<string, unknown>;
      setUpperBg(typeof saved.upper_bg === "string" ? saved.upper_bg : "");
      setLowerBg(typeof saved.lower_bg === "string" ? saved.lower_bg : "");
      setOverallBg(typeof saved.overall_bg === "string" ? saved.overall_bg : "");
      setCustomCss(typeof saved.custom_css === "string" ? saved.custom_css : "");
      toast.show("空间已保存");
    } catch (err) {
      if (sameView(uid, profileId)) {
        setSpaceError(err instanceof ApiError ? err.message : "保存空间失败");
      }
    } finally {
      setSavingSpace(false);
    }
  }

  async function addEmoji(e: FormEvent) {
    e.preventDefault();
    if (!current) return;
    const uid = current.account.uid;
    setEmojiBusy(true);
    setEmojiError("");
    try {
      const data = await request<{ emoji: Emoji }>("/api/emojis", {
        method: "POST",
        token: current.token,
        profileId,
        body: {
          name: emojiName.trim(),
          url: emojiURL.trim(),
          is_public: emojiPublic,
        },
      });
      if (!sameView(uid, profileId)) return;
      setEmojis((prev) => [data.emoji, ...prev]);
      setEmojisError("");
      setEmojiName("");
      setEmojiURL("");
      toast.show("表情已添加");
    } catch (err) {
      if (sameView(uid, profileId)) {
        setEmojiError(err instanceof ApiError ? err.message : "添加失败");
      }
    } finally {
      setEmojiBusy(false);
    }
  }

  async function removeEmoji(id: number) {
    if (!current) return;
    const uid = current.account.uid;
    try {
      await request(`/api/emojis/${id}`, {
        method: "DELETE",
        token: current.token,
        profileId,
      });
      if (!sameView(uid, profileId)) return;
      setEmojis((prev) => prev.filter((item) => item.id !== id));
      toast.show("表情已删除");
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "删除失败");
      }
    }
  }

  async function loadGroups(type: "favorite" | "follow" | "fan" = groupType) {
    if (!current) return;
    const uid = current.account.uid;
    if (!sameView(uid, profileId) || groupTypeRef.current !== type) return;
    const requestID = ++groupsRequest.current;
    setGroupsLoading(true);
    try {
      const data = await request<{ items: InteractionGroup[] }>(
        `/api/me/groups?type=${type}`,
        { token: current.token, profileId },
      );
      if (!sameView(uid, profileId) || groupTypeRef.current !== type || requestID !== groupsRequest.current) {
        return;
      }
      setGroups(data.items ?? []);
      setGroupsError("");
    } catch (err) {
      if (sameView(uid, profileId) && groupTypeRef.current === type && requestID === groupsRequest.current) {
        setGroupsError(err instanceof ApiError ? err.message : "读取分组失败");
      }
    } finally {
      if (sameView(uid, profileId) && groupTypeRef.current === type && requestID === groupsRequest.current) {
        setGroupsLoading(false);
      }
    }
  }

  async function addGroup(e: FormEvent) {
    e.preventDefault();
    if (!current) return;
    const uid = current.account.uid;
    const targetType = groupType;
    setGroupBusy(true);
    setGroupError("");
    try {
      await request("/api/me/groups", {
        method: "POST",
        token: current.token,
        profileId,
        body: { group_type: targetType, name: groupName.trim() },
      });
      if (!sameView(uid, profileId) || groupTypeRef.current !== targetType) return;
      setGroupName("");
      await loadGroups(targetType);
      if (!sameView(uid, profileId) || groupTypeRef.current !== targetType) return;
      toast.show("分组已创建");
    } catch (err) {
      if (sameView(uid, profileId)) {
        setGroupError(err instanceof ApiError ? err.message : "创建失败");
      }
    } finally {
      setGroupBusy(false);
    }
  }

  async function renameGroup(id: number) {
    if (!current || !editingName.trim()) return;
    const uid = current.account.uid;
    const targetType = groupType;
    try {
      await request(`/api/me/groups/${id}`, {
        method: "PATCH",
        token: current.token,
        profileId,
        body: { name: editingName.trim() },
      });
      if (!sameView(uid, profileId) || groupTypeRef.current !== targetType) return;
      setEditingGroup(null);
      await loadGroups(targetType);
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "改名失败");
      }
    }
  }

  async function deleteGroup(id: number) {
    if (!current || !window.confirm("删除这个分组？分组里的内容会回到未分组。")) return;
    const uid = current.account.uid;
    const targetType = groupType;
    try {
      await request(`/api/me/groups/${id}`, {
        method: "DELETE",
        token: current.token,
        profileId,
      });
      if (!sameView(uid, profileId) || groupTypeRef.current !== targetType) return;
      await loadGroups(targetType);
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "删除失败");
      }
    }
  }

  async function clearNotInterested() {
    if (!current) return;
    const uid = current.account.uid;
    setClearingPrefs(true);
    try {
      await request("/api/me/not-interested", {
        method: "DELETE",
        token: current.token,
        profileId,
      });
      if (!sameView(uid, profileId)) return;
      setNotInterestedCount(0);
      toast.show("已清除不感兴趣记录");
    } catch (err) {
      if (sameView(uid, profileId)) {
        toast.showError(err instanceof ApiError ? err.message : "清除失败");
      }
    } finally {
      setClearingPrefs(false);
    }
  }

  async function saveDanmakuWords(e: FormEvent) {
    e.preventDefault();
    if (!current || !danmakuWordsDirty) return;
    const words = danmakuBlockWords
      .split("\n")
      .map((word) => word.trim())
      .filter(Boolean);
    setSavingDanmakuWords(true);
    const ok = await patchGlobal({ danmaku_block_words: words });
    setSavingDanmakuWords(false);
    if (ok) {
      setDanmakuBlockWords(words.join("\n"));
      toast.show("弹幕屏蔽词已保存");
    }
  }

  async function saveBlacklist() {
    if (!blacklistDirty) return;
    const users = blacklistUsers
      .split("\n")
      .map((s) => s.trim())
      .filter(Boolean);
    const keywords = blacklistKeywords
      .split("\n")
      .map((s) => s.trim())
      .filter(Boolean);
    const domains = blacklistDomains
      .split("\n")
      .map((s) => s.trim())
      .filter(Boolean);
    setSavingBlacklist(true);
    const ok = await patchGlobal({
      blacklist_users: users,
      blacklist_keywords: keywords,
      blacklist_domains: domains,
    });
    setSavingBlacklist(false);
    if (ok) {
      setBlacklistUsers(users.join("\n"));
      setBlacklistKeywords(keywords.join("\n"));
      setBlacklistDomains(domains.join("\n"));
      toast.show("黑名单已保存");
    }
  }

  function scrollToSetting(el: HTMLElement | null, block: ScrollLogicalPosition) {
    if (!el) return;
    const reduce = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;
    el.scrollIntoView?.({ behavior: reduce ? "auto" : "smooth", block });
  }

  function jump(id: SectionId) {
    activeLock.current = Date.now() + 700;
    setActive(id);
    scrollToSetting(document.getElementById(id), "start");
  }

  function refreshSettingResults(value: string) {
    const next = filterSettingEntries(collectSettingEntries(settingsRootRef.current), value);
    setSettingResults(next);
    setSettingIndex(-1);
    return next;
  }

  function changeSettingQuery(value: string) {
    setSettingQuery(value);
    setSettingNote("");
    if (!value.trim()) {
      setSettingResults([]);
      setSettingOpen(false);
      setSettingIndex(-1);
      return;
    }
    refreshSettingResults(value);
    setSettingOpen(true);
  }

  function clearSettingSearch(focus = true) {
    setSettingQuery("");
    setSettingResults([]);
    setSettingOpen(false);
    setSettingIndex(-1);
    setSettingNote("");
    if (focus) settingsInputRef.current?.focus();
  }

  function clearSearchHit() {
    if (hitElRef.current) {
      hitElRef.current.removeAttribute("data-search-hit");
      hitElRef.current
        .closest<HTMLElement>(".setting-section")
        ?.style.removeProperty("content-visibility");
      hitElRef.current = null;
    }
    if (hitTimer.current) {
      window.clearTimeout(hitTimer.current);
      hitTimer.current = null;
    }
  }

  function jumpToSetting(entry: SettingEntry) {
    setSettingOpen(false);
    setSettingIndex(-1);
    activeLock.current = Date.now() + 700;
    setActive(entry.section);
    setSettingNote(`已跳到 ${entry.sectionLabel} · ${entry.label}`);
    clearSearchHit();
    const target = entry.target;
    const section = target.closest<HTMLElement>(".setting-section");
    if (section && !entry.isSection) {
      // Offscreen content-visibility sections only get their real height once
      // rendered; render the target section before measuring the jump.
      section.style.contentVisibility = "visible";
    }
    // Search results can be far down the page; an instant jump lands reliably
    // while the row flash provides the visual transition.
    const reduce =
      window.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;
    target.scrollIntoView?.({
      behavior: reduce ? "auto" : entry.isSection ? "smooth" : "auto",
      block: entry.isSection ? "start" : "center",
    });
    void target.offsetWidth;
    target.setAttribute("data-search-hit", "true");
    hitElRef.current = target;
    hitTimer.current = window.setTimeout(() => {
      clearSearchHit();
    }, 1800);
    if (!target.hasAttribute("tabindex")) target.setAttribute("tabindex", "-1");
    target.focus?.({ preventScroll: true });
  }

  useEffect(() => {
    if (!settingOpen) return;
    const onDown = (e: MouseEvent) => {
      if (settingsSearchRef.current && !settingsSearchRef.current.contains(e.target as Node)) {
        setSettingOpen(false);
        setSettingIndex(-1);
      }
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [settingOpen]);

  useEffect(() => {
    return () => {
      if (hitTimer.current) window.clearTimeout(hitTimer.current);
      hitElRef.current
        ?.closest<HTMLElement>(".setting-section")
        ?.style.removeProperty("content-visibility");
    };
  }, []);

  const logPages = Math.max(1, Math.ceil(logTotal / 20));
  const spaceBackgroundInvalid =
    !isValidSpaceBackground(upperBg) ||
    !isValidSpaceBackground(lowerBg) ||
    !isValidSpaceBackground(overallBg);
  const customCssError = validateSpaceCss(customCss);
  const currentLoginSession = loginSessions.find((item) => item.current);
  let visibleLoginSessions = loginSessions;
  if (!showAllSessions && loginSessions.length > 5) {
    visibleLoginSessions = loginSessions.slice(0, 5);
    if (currentLoginSession && !visibleLoginSessions.some((item) => item.id === currentLoginSession.id)) {
      visibleLoginSessions = [...visibleLoginSessions.slice(0, 4), currentLoginSession];
    }
  }

  return (
    <div ref={settingsRootRef}>
      {toast.node}
      <span className="sr-only" role="status">
        {settingNote}
      </span>
      <div className="page-head">
        <div>
          <span className="kicker">设置</span>
          <h1>设置</h1>
          <p className="sub">账号、画像、密钥、播放和隐私。</p>
        </div>
        <div className="head-meta">
          <span className="tag tag-local">UID {account.uid}</span>
          <span className="tag">{account.is_admin ? "管理员" : "用户"}</span>
        </div>
      </div>

      <div className="settings-layout">
        <div className="settings-rail">
          <div
            className="settings-search"
            ref={settingsSearchRef}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                e.preventDefault();
                if (settingOpen) {
                  setSettingOpen(false);
                  setSettingIndex(-1);
                } else {
                  clearSettingSearch();
                }
                return;
              }
              if (e.target !== settingsInputRef.current) return;
              if ((e.key === "ArrowDown" || e.key === "ArrowUp") && settingResults.length > 0) {
                e.preventDefault();
                if (!settingOpen) {
                  setSettingOpen(true);
                  return;
                }
                setSettingIndex((prev) => {
                  if (e.key === "ArrowDown") return (prev + 1) % settingResults.length;
                  return prev <= 0 ? settingResults.length - 1 : prev - 1;
                });
              } else if (e.key === "Enter") {
                if (!settingQuery.trim()) return;
                e.preventDefault();
                const chosen =
                  settingIndex >= 0 ? settingResults[settingIndex] : settingResults[0];
                if (chosen) jumpToSetting(chosen);
              }
            }}
          >
            <form
              className="settings-search-field"
              role="search"
              onSubmit={(e) => {
                e.preventDefault();
                if (settingResults[0]) jumpToSetting(settingResults[0]);
              }}
            >
              <Search size={14} strokeWidth={1.7} />
              <input
                ref={settingsInputRef}
                value={settingQuery}
                onChange={(e) => changeSettingQuery(e.target.value)}
                onFocus={() => {
                  if (settingQuery.trim()) {
                    refreshSettingResults(settingQuery);
                    setSettingOpen(true);
                  }
                }}
                placeholder="搜索设置项"
                aria-label="搜索设置项"
                role="combobox"
                aria-autocomplete="list"
                aria-expanded={settingOpen && Boolean(settingQuery.trim())}
                aria-controls={settingOpen && settingResults.length > 0 ? "settings-search-results" : undefined}
                aria-activedescendant={
                  settingIndex >= 0 && settingResults[settingIndex]
                    ? `settings-search-option-${settingIndex}`
                    : undefined
                }
                autoComplete="off"
                spellCheck={false}
              />
              {settingQuery && (
                <button
                  type="button"
                  className="settings-search-clear"
                  onClick={() => clearSettingSearch()}
                  aria-label="清除设置搜索"
                >
                  <X size={13} strokeWidth={1.8} />
                </button>
              )}
            </form>
            {settingOpen && settingQuery.trim() && (
              <div className="settings-search-panel">
                {settingResults.length > 0 ? (
                  <>
                    <div className="settings-search-head">
                      <span>设置项</span>
                      <span className="num">{settingResults.length} 项</span>
                    </div>
                    <div id="settings-search-results" role="listbox" aria-label="设置搜索结果">
                      {settingResults.map((entry, index) => (
                        <button
                          key={entry.key}
                          id={`settings-search-option-${index}`}
                          type="button"
                          role="option"
                          tabIndex={-1}
                          aria-selected={settingIndex === index}
                          data-active={settingIndex === index}
                          className="settings-search-result"
                          onMouseEnter={() => setSettingIndex(index)}
                          onClick={() => jumpToSetting(entry)}
                        >
                          <Search size={12} strokeWidth={1.7} />
                          <span className="settings-search-copy">
                            <strong>{entry.label}</strong>
                            <span>
                              {entry.isSection
                                ? entry.detail || "设置分组"
                                : `${entry.sectionLabel}${entry.detail ? ` · ${entry.detail}` : ""}`}
                            </span>
                          </span>
                        </button>
                      ))}
                    </div>
                  </>
                ) : (
                  <div className="settings-search-empty">
                    <p>没有找到“{settingQuery.trim()}”相关的设置项。</p>
                    <span>试试“自动播放”“黑名单”或“API”。</span>
                    <button
                      type="button"
                      className="btn btn-quiet"
                      onClick={() => clearSettingSearch()}
                    >
                      清空搜索
                    </button>
                  </div>
                )}
              </div>
            )}
          </div>
          <nav className="settings-index" aria-label="设置分组" ref={settingsIndexRef}>
            {sections.map(([id, label], i) => (
              <button
                key={id}
                data-section={id}
                data-active={active === id}
                aria-current={active === id ? "true" : undefined}
                onClick={() => jump(id)}
              >
                <span className="num" style={{ marginRight: 8, fontSize: 10, opacity: 0.55 }}>
                  0{i + 1}
                </span>
                {label}
              </button>
            ))}
          </nav>
        </div>

        <div>
          {/* ---------------------------------------------------------- */}
          <section className="setting-section" id="account">
            <header>
              <h2>账号</h2>
              <p>账号名、密码和 UID。</p>
            </header>

            <div className="setting-row">
              <div>
                <div className="label">UID</div>
                <p className="desc">注册顺序，不可改。</p>
              </div>
              <div className="readonly-value num">{account.uid}</div>
            </div>

            <div className="setting-row">
              <div>
                <div className="label">
                  账号名
                  {usernameDirty && <span className="tag tag-dirty">未保存</span>}
                </div>
                <p className="desc">每 7 天可改一次。</p>
              </div>
              <form className="control" onSubmit={saveUsername}>
                <input
                  className="input"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  maxLength={24}
                  aria-label="账号名"
                />
                <ErrorLine>{nameError}</ErrorLine>
                <div style={{ display: "flex", gap: 8, justifyContent: "flex-end" }}>
                  <button
                    className="btn btn-quiet"
                    type="button"
                    onClick={() => setUsername(account.username)}
                  >
                    还原
                  </button>
                  <button
                    className="btn"
                    disabled={savingName || !usernameDirty}
                  >
                    {savingName ? "保存中" : "保存"}
                  </button>
                </div>
              </form>
            </div>

            <div className="setting-row">
              <div>
                <div className="label">密码</div>
                <p className="desc">修改后其他设备退出登录。</p>
              </div>
              <div className="control inline">
                <button className="btn" onClick={() => setPasswordOpen(true)}>
                  <Lock size={14} strokeWidth={1.6} />
                  修改密码
                </button>
              </div>
            </div>

            <div className="setting-row">
              <div>
                <div className="label">登录设备</div>
                <p className="desc">撤销后该设备需要重新登录；修改密码也会让其他设备失效。</p>
              </div>
              <div className="control">
                {sessionsError && (
                  <InlineError
                    message={sessionsError}
                    onRetry={() => void loadLoginSessions()}
                    busy={sessionsLoading}
                  />
                )}
                {sessionsLoading && loginSessions.length === 0 && !sessionsError && (
                  <p className="hint" role="status">正在读取登录设备…</p>
                )}
                <div className="session-list">
                  {visibleLoginSessions.map((item) => (
                    <div className="session-item" key={item.id}>
                      <div>
                        <strong>
                          {sessionLabel(item.user_agent)}
                          {item.current && <span className="tag">当前</span>}
                        </strong>
                        <span className="hint">
                          {item.ip || "未知 IP"} · 最近 {formatDate(item.last_seen_at)}
                        </span>
                      </div>
                      <button
                        type="button"
                        className="btn btn-quiet"
                        disabled={sessionsBusy}
                        onClick={() => revokeDevice(item.id, item.current)}
                      >
                        {item.current ? "退出" : "撤销"}
                      </button>
                    </div>
                  ))}
                </div>
                {loginSessions.length > 5 && (
                  <div style={{ display: "flex", justifyContent: "flex-end" }}>
                    <button
                      type="button"
                      className="btn btn-quiet"
                      onClick={() => setShowAllSessions((v) => !v)}
                    >
                      {showAllSessions ? "收起设备列表" : `显示全部 ${loginSessions.length} 台设备`}
                    </button>
                  </div>
                )}
                {loginSessions.some((item) => !item.current) && (
                  <div style={{ display: "flex", justifyContent: "flex-end" }}>
                    <button
                      type="button"
                      className="btn btn-quiet"
                      disabled={sessionsBusy}
                      onClick={revokeOtherDevices}
                    >
                      退出其他设备
                    </button>
                  </div>
                )}
              </div>
            </div>

            <div className="setting-row">
              <div>
                <div className="label">
                  邮箱
                  {emailDirty && <span className="tag tag-dirty">未保存</span>}
                </div>
                <p className="desc">
                  用于验证和找回密码。
                  {account.email
                    ? account.email_verified_at
                      ? "当前邮箱已验证。"
                      : "当前邮箱还没验证。"
                    : "当前未绑定。"}
                </p>
              </div>
              <form className="control" onSubmit={saveEmail}>
                <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
                  <input
                    className="input"
                    type="email"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    placeholder="you@example.com"
                    aria-label="邮箱"
                    style={{ flex: 1, minWidth: 160 }}
                  />
                  <PasswordInput
                    className="email-password"
                    value={emailPassword}
                    onChange={setEmailPassword}
                    placeholder="当前密码"
                    autoComplete="current-password"
                    ariaLabel="当前密码"
                  />
                </div>
                <ErrorLine>{emailError}</ErrorLine>
                <div style={{ display: "flex", gap: 8, justifyContent: "flex-end", flexWrap: "wrap" }}>
                  {account.email && !account.email_verified_at && (
                    <button
                      className="btn btn-quiet"
                      type="button"
                      onClick={resendVerification}
                      disabled={sendingVerify}
                    >
                      {sendingVerify ? "发送中" : "重发验证邮件"}
                    </button>
                  )}
                  <button
                    className="btn btn-quiet"
                    type="button"
                    onClick={resetEmailForm}
                    disabled={!emailDirty || savingEmail}
                  >
                    还原
                  </button>
                  <button
                    className="btn"
                    disabled={savingEmail || !email.trim() || !emailPassword || !emailDirty}
                  >
                    {savingEmail ? "保存中" : "保存邮箱"}
                  </button>
                </div>
              </form>
            </div>

            <form onSubmit={saveLocation}>
              <div className="setting-row">
                <div>
                  <div className="label">
                    位置
                    {locationDirty && <span className="tag tag-dirty">未保存</span>}
                  </div>
                  <p className="desc">城市级，显示在空间。留空不显示。</p>
                </div>
                <div className="control" style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
                  <input
                    className="input"
                    value={locationCity}
                    onChange={(e) => setLocationCity(e.target.value)}
                    maxLength={40}
                    placeholder="比如 杭州"
                    aria-label="位置"
                    style={{ flex: 1, minWidth: 140 }}
                  />
                  <button
                    type="button"
                    className="btn btn-quiet"
                    onClick={resetLocationForm}
                    disabled={!locationDirty || savingLocation}
                  >
                    还原
                  </button>
                  <button className="btn" disabled={savingLocation || !locationDirty}>
                    {savingLocation ? "保存中" : "保存"}
                  </button>
                </div>
              </div>
            </form>

            <div className="setting-row">
              <div>
                <div className="label">本机账号</div>
                <p className="desc">这个浏览器里存了 {sessions.length} 个账号。</p>
              </div>
              <div className="control">
                <div className="profile-list">
                  {sessions.map((s) => (
                    <div className="profile-row" key={s.account.uid}>
                      <div>
                        <div className="name-line">
                          <strong>{s.account.username}</strong>
                          {s.account.uid === account.uid && <span className="tag tag-local">当前</span>}
                        </div>
                        <div className="meta">UID {s.account.uid}</div>
                      </div>
                      <div className="actions">
                        <button
                          className="btn btn-quiet"
                          disabled={s.account.uid === account.uid}
                          onClick={() => switchAccount(s.account.uid)}
                        >
                          切换
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
                <Link to="/login?add=1" className="btn btn-quiet">
                  <Plus size={14} strokeWidth={1.7} />
                  登录另一个账号
                </Link>
              </div>
            </div>
          </section>

          {/* ---------------------------------------------------------- */}

          <section className="setting-section" id="space">
            <header>
              <h2>空间</h2>
              <p>别人看到的你的主页。</p>
            </header>

            <form onSubmit={saveSpace}>
              <div className="setting-row">
                <div>
                  <div className="label">头像地址</div>
                  <p className="desc">http/https 外链，留空显示首字。</p>
                </div>
                <div className="control">
                  <input
                    className="input"
                    value={avatar}
                    onChange={(e) => setAvatar(e.target.value)}
                    placeholder="https://..."
                    aria-label="空间头像地址"
                  />
                </div>
              </div>

              <div className="setting-row">
                <div>
                  <div className="label">简介</div>
                  <p className="desc">最多 200 字。</p>
                </div>
                <div className="control">
                  <textarea
                    className="textarea"
                    rows={3}
                    value={bio}
                    onChange={(e) => setBio(e.target.value)}
                    maxLength={200}
                    placeholder="写一句介绍"
                    aria-label="空间简介"
                  />
                </div>
              </div>

              <div className="setting-row">
                <div>
                  <div className="label">快速主题</div>
                  <p className="desc">点一下套用三层背景，再在下面微调。</p>
                </div>
                <div className="control">
                  <SpaceThemePicker
                    compact
                    upper={upperBg}
                    lower={lowerBg}
                    overall={overallBg}
                    onApply={(theme) => {
                      setUpperBg(theme.upper);
                      setLowerBg(theme.lower);
                      setOverallBg(theme.overall);
                    }}
                  />
                </div>
              </div>

              <div className="setting-row">
                <div>
                  <div className="label">上部背景</div>
                  <p className="desc">颜色或图片地址。</p>
                </div>
                <div className="control">
                  <SpaceBackgroundControl
                    label="上部背景"
                    ariaLabel="空间上部背景"
                    value={upperBg}
                    placeholder="#f6f6f7 或 https://..."
                    onChange={setUpperBg}
                  />
                </div>
              </div>

              <div className="setting-row">
                <div>
                  <div className="label">下部背景</div>
                  <p className="desc">留空为白色。</p>
                </div>
                <div className="control">
                  <SpaceBackgroundControl
                    label="下部背景"
                    ariaLabel="空间下部背景"
                    value={lowerBg}
                    placeholder="#ffffff 或 https://..."
                    onChange={setLowerBg}
                  />
                </div>
              </div>

              <div className="setting-row">
                <div>
                  <div className="label">整体背景</div>
                  <p className="desc">覆盖上下背景。</p>
                </div>
                <div className="control">
                  <SpaceBackgroundControl
                    label="整体背景"
                    ariaLabel="空间整体背景"
                    value={overallBg}
                    placeholder="#fafafa 或 https://..."
                    onChange={setOverallBg}
                  />
                </div>
              </div>

              <div className="setting-row">
                <div>
                  <div className="label">自定义样式</div>
                  <p className="desc">最多 8KB，只写 CSS。</p>
                </div>
                <div className="control">
                  <textarea
                    className="textarea textarea-mono"
                    rows={10}
                    value={customCss}
                    onChange={(e) => setCustomCss(e.target.value)}
                    maxLength={8192}
                    placeholder={".space { padding: 48px 24px; }\n.header { border-bottom: 0; }\n.name { font-size: 30px; }"}
                    aria-label="空间自定义 CSS"
                    aria-invalid={customCssError ? true : undefined}
                  />
                  {customCssError && (
                    <span className="bg-invalid" role="alert">
                      {customCssError}
                    </span>
                  )}
                  <span className="hint">{customCss.length} / 8192</span>
                </div>
              </div>

              <div className="setting-row">
                <div>
                  <div className="label">
                    预览
                    {spaceDirty && <span className="tag tag-dirty">未保存</span>}
                  </div>
                  <p className="desc">保存后到空间查看。</p>
                </div>
                <div className="control">
                  <ErrorLine>{spaceError}</ErrorLine>
                  <div style={{ display: "flex", gap: 8, justifyContent: "flex-end", flexWrap: "wrap" }}>
                    <Link to={`/u/${account.uid}`} className="btn btn-quiet">
                      查看空间
                    </Link>
                    <button
                      type="button"
                      className="btn btn-quiet"
                      onClick={resetSpaceForm}
                      disabled={!spaceDirty || savingSpace}
                    >
                      还原
                    </button>
                    <button
                      className="btn btn-primary"
                      disabled={
                        savingSpace ||
                        spaceBackgroundInvalid ||
                        Boolean(customCssError) ||
                        !spaceDirty
                      }
                    >
                      {savingSpace ? "保存中" : "保存空间"}
                    </button>
                  </div>
                </div>
              </div>
            </form>
          </section>

          <section className="setting-section" id="emoji">
            <header>
              <h2>表情</h2>
              <p>评论里用 :名字: 调用，最多 100 个。</p>
            </header>

            <form onSubmit={addEmoji}>
              <div className="setting-row">
                <div>
                  <div className="label">名字</div>
                  <p className="desc">字母、数字、下划线或中文。</p>
                </div>
                <div className="control">
                  <input
                    className="input"
                    value={emojiName}
                    onChange={(e) => setEmojiName(e.target.value)}
                    maxLength={32}
                    placeholder="比如 wave"
                    aria-label="表情名字"
                  />
                </div>
              </div>

              <div className="setting-row">
                <div>
                  <div className="label">图片地址</div>
                  <p className="desc">http/https 外链。</p>
                </div>
                <div className="control">
                  <input
                    className="input"
                    value={emojiURL}
                    onChange={(e) => setEmojiURL(e.target.value)}
                    placeholder="https://..."
                    aria-label="表情图片地址"
                  />
                </div>
              </div>

              <div className="setting-row">
                <div>
                  <div className="label">公开</div>
                  <p className="desc">公开后其他人也能用。</p>
                </div>
                <div className="control inline">
                  <button
                    type="button"
                    className="switch"
                    data-on={emojiPublic}
                    role="switch"
                    aria-checked={emojiPublic}
                    aria-label="公开表情"
                    onClick={() => setEmojiPublic((v) => !v)}
                  />
                </div>
              </div>

              <div className="setting-row">
                <div>
                  <div className="label">添加</div>
                  <ErrorLine>{emojiError}</ErrorLine>
                </div>
                <div className="control">
                  <button
                    className="btn btn-primary"
                    disabled={emojiBusy || !emojiName.trim() || !emojiURL.trim()}
                  >
                    {emojiBusy ? "添加中" : "添加表情"}
                  </button>
                </div>
              </div>
            </form>

            {emojisError && (
              <InlineError
                message={emojisError}
                onRetry={() => void loadEmojis()}
                busy={emojisLoading}
              />
            )}
            {emojisLoading && emojis.length === 0 && !emojisError && (
              <p className="hint" role="status">正在读取表情…</p>
            )}
            {emojis.some((item) => item.is_mine) && (
              <div className="emoji-manage">
                {emojis
                  .filter((item) => item.is_mine)
                  .map((item) => (
                    <div className="emoji-manage-row" key={item.id}>
                      <img
                        src={item.url}
                        alt={item.name}
                        loading="lazy"
                        decoding="async"
                        referrerPolicy="no-referrer"
                      />
                      <div>
                        <strong>:{item.name}:</strong>
                        <span>{item.is_public ? "公开" : "私有"}</span>
                      </div>
                      <button
                        type="button"
                        className="btn btn-quiet"
                        aria-label={`删除 ${item.name}`}
                        onClick={() => removeEmoji(item.id)}
                      >
                        <Trash2 size={14} strokeWidth={1.6} />
                      </button>
                    </div>
                  ))}
              </div>
            )}
          </section>

          <section className="setting-section" id="profiles">
            <header>
              <h2>画像</h2>
              <p>画像独立记录推荐和互动，最多 20 个。</p>
            </header>

            <div className="setting-row">
              <div>
                <div className="label">画像列表</div>
                <p className="desc">切换只影响当前浏览器。</p>
              </div>
              <div className="control">
                <div className="profile-list">
                  {profileList.map((p) => (
                    <div className="profile-row" key={p.id}>
                      <div>
                        <div className="name-line">
                          <strong>{p.name}</strong>
                          {p.is_default && <span className="tag">默认</span>}
                          {p.id === profileId && <span className="tag tag-local">使用中</span>}
                        </div>
                        <div className="meta">{p.id.slice(0, 8)}</div>
                      </div>
                      <div className="actions">
                        <button
                          className="btn btn-quiet"
                          disabled={p.id === profileId}
                          onClick={() => selectProfile(p.id)}
                        >
                          切换到
                        </button>
                        <button
                          className="btn btn-quiet"
                          onClick={() => {
                            setProfileModal({ mode: "rename", profile: p });
                            setProfileName(p.name);
                          }}
                        >
                          改名
                        </button>
                        {!p.is_default && (
                          <button
                            className="btn btn-quiet"
                            onClick={() => removeProfile(p)}
                            aria-label={`删除画像 ${p.name}`}
                          >
                            <Trash2 size={14} strokeWidth={1.6} />
                          </button>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
                <button
                  className="btn btn-quiet"
                  onClick={() => {
                    setProfileModal({ mode: "create" });
                    setProfileName("");
                  }}
                >
                  <Plus size={14} strokeWidth={1.7} />
                  新建画像
                </button>
              </div>
            </div>
          </section>

          {/* ---------------------------------------------------------- */}
          <section className="setting-section" id="api">
            <header>
              <h2>API</h2>
              <p>两把密钥同时校验，只显示一次。</p>
            </header>

            {keysError && (
              <InlineError
                message={keysError}
                onRetry={() => void loadKeys()}
                busy={keysLoading}
              />
            )}
            {keysLoading && keys.length === 0 && !keysError && (
              <p className="hint" role="status">正在读取密钥…</p>
            )}
            {keys.map((k) => (
              <div className="setting-row" key={k.slot}>
                <div>
                  <div className="label">
                    第 {k.slot} 把密钥
                    <span style={{ marginLeft: 8 }}>
                      <span className={`dot ${k.present ? "on" : ""}`} style={{ display: "inline-block" }} />
                    </span>
                  </div>
                  <p className="desc">
                    {k.present
                      ? `已生成${k.created_at ? ` · ${new Date(k.created_at).toLocaleDateString("zh-CN")}` : ""}，删除后立即失效。`
                      : "尚未生成。"}
                  </p>
                </div>
                <div className="control">
                  <div className="key-slot">
                    <div className="key-head">
                      <span className="key-status">
                        <span className={`dot ${k.present ? "on" : ""}`} />
                        {k.present ? "已启用" : "未设置"}
                      </span>
                      <div className="key-actions">
                        <button
                          className="btn btn-quiet"
                          disabled={busySlot === k.slot}
                          onClick={() => issueKey(k.slot)}
                        >
                          {k.present ? "重生成" : "生成"}
                        </button>
                        {k.present && (
                          <button
                            className="btn btn-quiet"
                            disabled={busySlot === k.slot}
                            onClick={() => deleteKey(k.slot)}
                          >
                            删除
                          </button>
                        )}
                      </div>
                    </div>
                    {k.present && (
                      <div style={{ display: "flex", gap: 6 }}>
                        <input
                          className="input"
                          style={{ minHeight: 32, fontSize: 12 }}
                          placeholder="备注，例如：手机脚本"
                          aria-label={`第 ${k.slot} 把密钥备注`}
                          value={notes[k.slot] ?? ""}
                          maxLength={120}
                          onChange={(e) =>
                            setNotes((prev) => ({ ...prev, [k.slot]: e.target.value }))
                          }
                        />
                        <button className="btn btn-quiet" onClick={() => saveNote(k.slot)}>
                          存
                        </button>
                      </div>
                    )}
                  </div>
                </div>
              </div>
            ))}

            <div className="setting-row">
              <div>
                <div className="label">调用方式</div>
                <p className="desc">账号级接口需要 UID 和两把密钥。</p>
              </div>
              <div className="control">
                <pre className="api-snippet">{`curl ${window.location.origin}/api/v1/me \\
  -H "X-Uid: ${account.uid}" \\
  -H "X-Api-Key: <第一把>" \\
  -H "X-Api-Key2: <第二把>"`}</pre>
                {account.is_admin && (
                  <Link to="/admin/settings" className="btn btn-quiet" style={{ justifySelf: "start" }}>
                    查看全站配置
                    <ArrowUpRight size={14} strokeWidth={1.6} />
                  </Link>
                )}
              </div>
            </div>
          </section>

          {/* ---------------------------------------------------------- */}
          <section className="setting-section" id="groups">
            <header>
              <h2>分组</h2>
              <p>收藏、关注和粉丝可以分开整理，最多各 20 个。</p>
            </header>

            <div className="rank-switch" role="tablist" aria-label="分组类型" onKeyDown={handleTabListKeys}>
              <button
                role="tab"
                aria-selected={groupType === "favorite"}
                data-active={groupType === "favorite"}
                onClick={() => setGroupType("favorite")}
              >
                收藏分组
              </button>
              <button
                role="tab"
                aria-selected={groupType === "follow"}
                data-active={groupType === "follow"}
                onClick={() => setGroupType("follow")}
              >
                关注分组
              </button>
              <button
                role="tab"
                aria-selected={groupType === "fan"}
                data-active={groupType === "fan"}
                onClick={() => setGroupType("fan")}
              >
                粉丝分组
              </button>
            </div>

            <form onSubmit={addGroup}>
              <div className="setting-row">
                <div>
                  <div className="label">新建分组</div>
                  <ErrorLine>{groupError}</ErrorLine>
                </div>
                <div className="control" style={{ display: "flex", gap: 8 }}>
                  <input
                    className="input"
                    value={groupName}
                    onChange={(e) => setGroupName(e.target.value)}
                    maxLength={20}
                    placeholder="比如 稍后看"
                    aria-label="分组名"
                  />
                  <button className="btn" disabled={groupBusy || !groupName.trim()}>
                    {groupBusy ? "创建中" : "新建"}
                  </button>
                </div>
              </div>
            </form>

            <div className="group-manage-list">
              {groupsError && (
                <InlineError
                  message={groupsError}
                  onRetry={() => setGroupsRetry((v) => v + 1)}
                  busy={groupsLoading}
                />
              )}
              {groupsLoading && groups.length === 0 && !groupsError && (
                <p className="hint" role="status">正在读取分组…</p>
              )}
              {!groupsLoading && !groupsError && groups.length === 0 && (
                <p className="hint">还没有分组。</p>
              )}
              {groups.map((group) => (
                <div className="group-manage-row" key={group.id}>
                  {editingGroup === group.id ? (
                    <input
                      className="input"
                      value={editingName}
                      onChange={(e) => setEditingName(e.target.value)}
                      maxLength={20}
                      autoFocus
                      aria-label="新的分组名"
                    />
                  ) : (
                    <strong>{group.name}</strong>
                  )}
                  <span className="hint">{group.count} 条</span>
                  {editingGroup === group.id ? (
                    <>
                      <button className="btn btn-quiet" onClick={() => renameGroup(group.id)}>
                        保存
                      </button>
                      <button className="btn btn-quiet" onClick={() => setEditingGroup(null)}>
                        取消
                      </button>
                    </>
                  ) : (
                    <>
                      <button
                        className="btn btn-quiet"
                        onClick={() => {
                          setEditingGroup(group.id);
                          setEditingName(group.name);
                        }}
                      >
                        改名
                      </button>
                      <button className="btn btn-quiet" onClick={() => deleteGroup(group.id)}>
                        删除
                      </button>
                    </>
                  )}
                </div>
              ))}
            </div>
          </section>

          <section className="setting-section" id="triggers">
            <header>
              <h2>触发规则</h2>
              <p>点赞、收藏、投币、转发或评论时，用 CEL 条件判断是否记录或发通知。</p>
            </header>

            <form onSubmit={createTrigger}>
              <div className="setting-row">
                <div>
                  <div className="label">新建规则</div>
                  <p className="desc">
                    可用变量：action、active、comment、title、author、platform、duration、views、likes、favorites、comments、coins、shares。规则命中后 1 分钟内不重复触发。
                  </p>
                </div>
                <div className="control">
                  <input
                    className="input"
                    value={triggerName}
                    onChange={(e) => setTriggerName(e.target.value)}
                    maxLength={80}
                    placeholder="规则名，比如 长视频点赞记录"
                    aria-label="规则名"
                  />
                  <textarea
                    className="textarea textarea-mono"
                    value={triggerCondition}
                    onChange={(e) => setTriggerCondition(e.target.value)}
                    rows={3}
                    maxLength={1000}
                    aria-label="CEL 条件"
                    placeholder='action == "like" && duration > 300.0'
                  />
                  <select
                    className="input"
                    value={triggerAction}
                    onChange={(e) => setTriggerAction(e.target.value as "log" | "notify")}
                    aria-label="动作"
                  >
                    <option value="log">写入触发日志</option>
                    <option value="notify">发站内通知</option>
                  </select>
                  <ErrorLine>{triggerError}</ErrorLine>
                  <div style={{ display: "flex", justifyContent: "flex-end" }}>
                    <button className="btn" disabled={triggerBusy}>
                      {triggerBusy ? "创建中" : "添加规则"}
                    </button>
                  </div>
                </div>
              </div>
            </form>

            <div className="trigger-list">
              {triggersError && (
                <InlineError
                  message={triggersError}
                  onRetry={() => void loadTriggers()}
                  busy={triggersLoading}
                />
              )}
              {triggersLoading && triggers.length === 0 && !triggersError && (
                <p className="hint" role="status">正在读取规则…</p>
              )}
              {!triggersLoading && !triggersError && triggers.length === 0 && (
                <p className="hint">还没有规则。</p>
              )}
              {triggers.map((rule) => (
                <div className="trigger-item" key={rule.id}>
                  <div>
                    <strong>{rule.name}</strong>
                    <code className="trigger-condition">{rule.condition}</code>
                    <span className="hint">
                      {rule.action === "notify" ? "站内通知" : "触发日志"}
                      {rule.last_fired ? ` · 上次命中 ${formatDate(rule.last_fired)}` : " · 尚未命中"}
                    </span>
                  </div>
                  <div className="trigger-actions">
                    <button
                      type="button"
                      className="btn btn-quiet"
                      onClick={() => toggleTrigger(rule)}
                    >
                      {rule.enabled ? "停用" : "启用"}
                    </button>
                    <button
                      type="button"
                      className="btn btn-quiet"
                      onClick={() => deleteTrigger(rule.id)}
                    >
                      删除
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </section>

          <section className="setting-section" id="playback">
            <header>
              <h2>播放</h2>
              <p>播放器偏好。</p>
            </header>

            <div className="setting-row">
              <div>
                <div className="label">默认清晰度</div>
                <p className="desc">自动跟随网络，锁定后不再切换。</p>
              </div>
              <div className="control">
                <select
                  className="select"
                  value={playbackQuality}
                  onChange={(e) => patchGlobal({ player_quality: e.target.value })}
                  aria-label="默认清晰度"
                >
                  <option value="auto">自动</option>
                  <option value="1080p">1080p</option>
                  <option value="720p">720p</option>
                  <option value="480p">480p</option>
                </select>
              </div>
            </div>

            <div className="setting-row">
              <div>
                <div className="label">自动播放</div>
                <p className="desc">进入播放页自动开始。</p>
              </div>
              <div className="control inline">
                <button
                  className="switch"
                  data-on={autoplay}
                  role="switch"
                  aria-checked={autoplay}
                  aria-label="自动播放"
                  onClick={() => patchGlobal({ player_autoplay: !autoplay })}
                />
              </div>
            </div>

            <div className="setting-row">
              <div>
                <div className="label">显示弹幕</div>
                <p className="desc">关闭后不显示，弹幕仍会接收。</p>
              </div>
              <div className="control inline">
                <button
                  className="switch"
                  data-on={danmakuOn}
                  role="switch"
                  aria-checked={danmakuOn}
                  aria-label="显示弹幕"
                  onClick={() => patchGlobal({ danmaku_enabled: !danmakuOn })}
                />
              </div>
            </div>

            <div className="setting-row">
              <div>
                <div className="label">弹幕透明度</div>
                <p className="desc">当前 {Math.round(opacityDraft * 100)}%。</p>
              </div>
              <div className="control">
                <input
                  className="range"
                  type="range"
                  min={0.15}
                  max={1}
                  step={0.05}
                  value={opacityDraft}
                  onChange={(e) => {
                    const value = Number(e.target.value);
                    setOpacityDraft(value);
                    if (opacityTimer.current) window.clearTimeout(opacityTimer.current);
                    opacityTimer.current = window.setTimeout(() => {
                      patchGlobal({ danmaku_opacity: value });
                    }, 350);
                  }}
                  aria-label="弹幕透明度"
                />
              </div>
            </div>
            <div className="setting-row">
              <div>
                <div className="label">弹幕密度</div>
                <p className="desc">只影响画面上的显示数量，弹幕本身不丢。</p>
              </div>
              <div className="control">
                <select
                  className="select"
                  value={danmakuDensity}
                  onChange={(e) => patchGlobal({ danmaku_density: Number(e.target.value) })}
                  aria-label="弹幕密度"
                >
                  <option value={1}>全部</option>
                  <option value={0.75}>较多</option>
                  <option value={0.5}>一半</option>
                  <option value={0.25}>较少</option>
                </select>
              </div>
            </div>

            <form onSubmit={saveDanmakuWords}>
              <div className="setting-row">
                <div>
                  <div className="label">
                    弹幕屏蔽词
                    {danmakuWordsDirty && <span className="tag tag-dirty">未保存</span>}
                  </div>
                  <p className="desc">一行一个词，命中就不显示。</p>
                </div>
                <div className="control">
                  <textarea
                    className="textarea"
                    value={danmakuBlockWords}
                    onChange={(e) => setDanmakuBlockWords(e.target.value)}
                    placeholder={"剧透\n广告"}
                    aria-label="弹幕屏蔽词"
                    rows={3}
                  />
                  <div style={{ display: "flex", justifyContent: "flex-end", gap: 8 }}>
                    <button
                      type="button"
                      className="btn btn-quiet"
                      onClick={resetDanmakuWords}
                      disabled={!danmakuWordsDirty || savingDanmakuWords}
                    >
                      还原
                    </button>
                    <button className="btn" disabled={savingDanmakuWords || !danmakuWordsDirty}>
                      {savingDanmakuWords ? "保存中" : "保存屏蔽词"}
                    </button>
                  </div>
                </div>
              </div>
            </form>
          </section>

          {/* ---------------------------------------------------------- */}
          <section className="setting-section" id="privacy">
            <header>
              <h2>隐私</h2>
              <p>根据互动和关注调整排序，关闭个性化后退回全站热门。</p>
            </header>

            <div className="setting-row">
              <div>
                <div className="label">个性化推荐</div>
                <p className="desc">关闭后点赞、收藏、投币、评论、观看和关注不再影响首页排序，“不感兴趣”仍会记录。</p>
              </div>
              <div className="control inline">
                <button
                  className="switch"
                  data-on={personalized}
                  role="switch"
                  aria-checked={personalized}
                  aria-label="个性化推荐"
                  onClick={() => patchGlobal({ personalized_feed: !personalized })}
                />
              </div>
            </div>

            <div className="setting-row">
              <div>
                <div className="label">不感兴趣记录</div>
                <p className="desc">排序会参考点赞、收藏、投币、评论、观看和关注；不感兴趣只降低当前画像的相似内容权重，不隐藏稿件，也不影响其他人。</p>
              </div>
              <div className="control inline">
                {notInterestedError ? (
                  <>
                    <span className="hint" role="alert">暂时读不到</span>
                    <button
                      type="button"
                      className="btn btn-quiet"
                      disabled={notInterestedLoading}
                      onClick={() => void loadNotInterested()}
                    >
                      <RefreshCw
                        size={12}
                        strokeWidth={1.7}
                        className={notInterestedLoading ? "spin" : ""}
                      />
                      {notInterestedLoading ? "重试中" : "重试"}
                    </button>
                  </>
                ) : (
                  <span className="hint">
                    {notInterestedLoading ? "读取中" : `${notInterestedCount} 条`}
                  </span>
                )}
                <button
                  className="btn btn-quiet"
                  disabled={
                    clearingPrefs ||
                    notInterestedLoading ||
                    Boolean(notInterestedError) ||
                    notInterestedCount === 0
                  }
                  onClick={clearNotInterested}
                >
                  {clearingPrefs ? "清除中" : "清除"}
                </button>
              </div>
            </div>

            <div className="setting-row">
              <div>
                <div className="label">屏蔽用户</div>
                <p className="desc">一行一个账号名。</p>
              </div>
              <div className="control">
                <textarea
                  className="textarea"
                  value={blacklistUsers}
                  onChange={(e) => setBlacklistUsers(e.target.value)}
                  placeholder={"spam-account\n另一个账号名"}
                  aria-label="屏蔽用户"
                  rows={4}
                />
              </div>
            </div>

            <div className="setting-row">
              <div>
                <div className="label">屏蔽来源域名</div>
                <p className="desc">一行一个域名，例如 bilibili.com。</p>
              </div>
              <div className="control">
                <textarea
                  className="textarea"
                  value={blacklistDomains}
                  onChange={(e) => setBlacklistDomains(e.target.value)}
                  placeholder={"bad.example\nspam.example"}
                  aria-label="屏蔽来源域名"
                  rows={3}
                />
              </div>
            </div>

            <div className="setting-row">
              <div>
                <div className="label">
                  关键词过滤
                  {blacklistDirty && <span className="tag tag-dirty">未保存</span>}
                </div>
                <p className="desc">一行一个词；保存会同时保存上面的屏蔽用户和来源域名。</p>
              </div>
              <div className="control">
                <textarea
                  className="textarea"
                  value={blacklistKeywords}
                  onChange={(e) => setBlacklistKeywords(e.target.value)}
                  placeholder={"剧透\n广告"}
                  aria-label="关键词过滤"
                  rows={4}
                />
                <div style={{ display: "flex", justifyContent: "flex-end", gap: 8 }}>
                  <button
                    type="button"
                    className="btn btn-quiet"
                    onClick={resetBlacklistForm}
                    disabled={!blacklistDirty || savingBlacklist}
                  >
                    还原
                  </button>
                  <button
                    className="btn"
                    onClick={saveBlacklist}
                    disabled={savingBlacklist || !blacklistDirty}
                  >
                    {savingBlacklist ? "保存中" : "保存黑名单"}
                  </button>
                </div>
              </div>
            </div>
          </section>

          {/* ---------------------------------------------------------- */}
          <section className="setting-section" id="logs">
            <header>
              <h2>日志</h2>
              <p>当前画像的操作记录。</p>
            </header>

            <div className="setting-row">
              <div>
                <div className="label">筛选</div>
                <p className="desc">按动作筛选。</p>
              </div>
              <div className="control">
                <select
                  className="select"
                  value={logAction}
                  onChange={(e) => {
                    setLogAction(e.target.value);
                    loadLogs(1, e.target.value);
                  }}
                  aria-label="日志动作筛选"
                >
                  <option value="">全部动作</option>
                  {actionGroups.map((group) => (
                    <optgroup key={group.label} label={group.label}>
                      {group.actions.map(([key, label]) => (
                        <option key={key} value={key}>
                          {label}
                        </option>
                      ))}
                    </optgroup>
                  ))}
                </select>
              </div>
            </div>

            <div style={{ marginTop: 18 }}>
              {logsError && (
                <InlineError
                  message={logsError}
                  onRetry={() => void loadLogs(logPage, logAction)}
                  busy={logsBusy}
                />
              )}
              <div style={{ display: "flex", justifyContent: "flex-end", marginBottom: 8 }}>
                <button
                  className="btn btn-quiet"
                  onClick={() => loadLogs(logPage, logAction)}
                  disabled={logsBusy}
                >
                  <RefreshCw size={13} strokeWidth={1.6} className={logsBusy ? "spin" : ""} />
                  刷新
                </button>
              </div>
              <table className="log-table">
                <thead>
                  <tr>
                    <th>时间</th>
                    <th>动作</th>
                    <th>对象</th>
                    <th>IP</th>
                  </tr>
                </thead>
                <tbody>
                  {logs.length === 0 && (
                    <tr>
                      <td colSpan={4} style={{ color: "var(--ink-3)" }}>
                        {logsBusy ? "正在读" : logsError ? "暂时读不到" : "还没有记录"}
                      </td>
                    </tr>
                  )}
                  {logs.map((log) => (
                    <tr key={log.id}>
                      <td>{new Date(log.created_at).toLocaleString("zh-CN")}</td>
                      <td className="action">{actionLabels[log.action] ?? log.action}</td>
                      <td>
                        {log.target_type
                          ? targetLabels[log.target_type] ?? log.target_type
                          : "-"}
                        {log.target_id ? ` / ${log.target_id}` : ""}
                      </td>
                      <td className="num">{log.ip_address ?? "-"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <div className="pagination">
                <span>
                  共 {logTotal} 条 · 第 {logPage} / {logPages} 页
                </span>
                <span style={{ display: "flex", gap: 6 }}>
                  <button
                    className="btn btn-quiet"
                    disabled={logPage <= 1 || logsBusy}
                    onClick={() => loadLogs(logPage - 1, logAction)}
                  >
                    上一页
                  </button>
                  <button
                    className="btn btn-quiet"
                    disabled={logPage >= logPages || logsBusy}
                    onClick={() => loadLogs(logPage + 1, logAction)}
                  >
                    下一页
                  </button>
                </span>
              </div>
            </div>
          </section>
        </div>
      </div>

      {passwordOpen && (
        <Modal title="修改密码" onClose={() => setPasswordOpen(false)}>
          <form onSubmit={savePassword} className="form-stack" style={{ marginTop: 20 }}>
            <div className="field">
              <label htmlFor="old-pass">当前密码</label>
              <PasswordInput
                id="old-pass"
                value={oldPassword}
                onChange={setOldPassword}
                autoComplete="current-password"
                autoFocus
              />
            </div>
            <div className="field">
              <label htmlFor="new-pass">新密码</label>
              <PasswordInput
                id="new-pass"
                value={newPassword}
                onChange={setNewPassword}
                autoComplete="new-password"
              />
            </div>
            <div className="field">
              <label htmlFor="confirm-pass">再输一次新密码</label>
              <PasswordInput
                id="confirm-pass"
                value={confirmPassword}
                onChange={setConfirmPassword}
                autoComplete="new-password"
              />
            </div>
            <ErrorLine>{passwordError}</ErrorLine>
            <div className="modal-actions">
              <button type="button" className="btn btn-quiet" onClick={() => setPasswordOpen(false)}>
                取消
              </button>
              <button className="btn btn-primary" disabled={savingPassword}>
                {savingPassword ? "保存中" : "更新密码"}
              </button>
            </div>
          </form>
        </Modal>
      )}

      {profileModal && (
        <Modal
          title={profileModal.mode === "create" ? "新建画像" : "重命名画像"}
          onClose={() => setProfileModal(null)}
        >
          <form onSubmit={submitProfile} className="form-stack" style={{ marginTop: 20 }}>
            <div className="field">
              <label htmlFor="profile-name">画像名称</label>
              <input
                id="profile-name"
                className="input"
                value={profileName}
                onChange={(e) => setProfileName(e.target.value)}
                maxLength={24}
                autoFocus
              />
              <span className="hint">
                新画像从零开始积累，不会继承默认画像的历史。最多 20 个。
              </span>
            </div>
            <ErrorLine>{profileError}</ErrorLine>
            <div className="modal-actions">
              <button type="button" className="btn btn-quiet" onClick={() => setProfileModal(null)}>
                取消
              </button>
              <button className="btn btn-primary">
                {profileModal.mode === "create" ? "建立" : "保存"}
              </button>
            </div>
          </form>
        </Modal>
      )}

      {keyReveal && (
        <Modal title="密钥只显示这一次" onClose={() => setKeyReveal(null)}>
          <div className="key-reveal" style={{ marginTop: 18 }}>
            <div className="warn" style={{ display: "flex", alignItems: "center", gap: 7 }}>
              <AlertTriangle size={14} strokeWidth={1.7} />
              关掉这个窗口后，平台无法再显示它。丢了只能重新生成。
            </div>
            <code className="key-value">{keyReveal.key}</code>
            <div style={{ display: "flex", justifyContent: "space-between", gap: 10 }}>
              <CopyButton value={keyReveal.key} label="复制密钥" />
              <button className="btn" onClick={() => setKeyReveal(null)}>
                <Check size={14} strokeWidth={1.8} />
                我已保存
              </button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  );
}
