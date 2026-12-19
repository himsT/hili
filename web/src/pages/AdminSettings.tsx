import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { AlertTriangle, ArrowLeft, Save } from "lucide-react";
import { ApiError, request } from "../lib/api";
import { useSession } from "../lib/session";
import { ErrorLine, useToast } from "../components/ui";
import { useDocumentTitle } from "../lib/title";

type SettingRow = {
  key: string;
  label: string;
  desc: string;
  type: "text" | "bool" | "number" | "nullable-number" | "heat" | "json";
};

const schema: SettingRow[] = [
  {
    key: "site_name",
    label: "站点名称",
    desc: "导航、标题和所有对外文案都读这个值。保存后立即生效。",
    type: "text",
  },
  {
    key: "registration_open",
    label: "开放注册",
    desc: "关闭后注册接口直接拒绝。已有账号不受影响。",
    type: "bool",
  },
  {
    key: "email_verification_enabled",
    label: "邮箱验证",
    desc: "打开后，未验证邮箱的账号不能发稿和评论。首期默认关闭。",
    type: "bool",
  },
  {
    key: "personalized_feed_enabled",
    label: "个性化推荐总开关",
    desc: "关闭后全站退回热门排序。用户自己的开关仍然有效。",
    type: "bool",
  },
  {
    key: "audit_log_retention_days",
    label: "日志保留天数",
    desc: "留空表示永久保存。清理任务按这个值删除旧日志。",
    type: "nullable-number",
  },
  {
    key: "ytdlp_concurrency",
    label: "解析并发",
    desc: "同一实例同时运行的 yt-dlp 进程上限。改大之前先看内存。",
    type: "number",
  },
  {
    key: "ip_rate_limit",
    label: "公开接口限流",
    desc: "每个 IP 每分钟可以调用几次无账号接口。",
    type: "number",
  },
  {
    key: "heat_half_life_days",
    label: "热度半衰期",
    desc: "排行榜热度按这个天数衰减。数值越小，新内容越占优势。",
    type: "number",
  },
  {
    key: "server_port",
    label: "服务端口",
    desc: "写入数据库后不会改动正在运行的进程。改 config.toml 并重启才会生效。",
    type: "number",
  },
  {
    key: "heat_weights",
    label: "热度权重",
    desc: "只计算站内互动。源平台数字不进这个公式。",
    type: "heat",
  },
  {
    key: "default_profile_template",
    label: "默认主页模板",
    desc: "对象格式，支持 custom_css 字符串。用户自己的 CSS 优先。",
    type: "json",
  },
];

const heatKeys = ["like", "comment", "favorite", "coin", "share", "view"] as const;
const heatDefaults: Record<string, number> = {
  like: 3,
  comment: 5,
  favorite: 4,
  coin: 3,
  share: 2,
  view: 0.1,
};
const heatLabels: Record<string, string> = {
  like: "点赞",
  comment: "评论",
  favorite: "收藏",
  coin: "投币",
  share: "转发",
  view: "播放",
};

type Stats = {
  accounts: number;
  profiles: number;
  videos: number;
  comments: number;
  blocked_streams: number;
  blocked_events: number;
};

export default function AdminSettings() {
  const { current, profileId, reloadSite } = useSession();
  const toast = useToast();
  const [values, setValues] = useState<Record<string, unknown>>({});
  const [dirty, setDirty] = useState<Set<string>>(new Set());
  const [stats, setStats] = useState<Stats | null>(null);
  const [effectivePort, setEffectivePort] = useState<number | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const loadRequest = useRef(0);
  const saveBusy = useRef(false);

  const load = useCallback(async () => {
    if (!current) return;
    const requestID = ++loadRequest.current;
    setLoading(true);
    try {
      const [settingsRes, statsRes] = await Promise.all([
        request<{
          settings: { key: string; value: unknown }[];
          effective_port: number;
        }>("/api/admin/settings", { token: current.token, profileId }),
        request<Stats>("/api/admin/stats", { token: current.token, profileId }),
      ]);
      if (requestID !== loadRequest.current) return;
      const next: Record<string, unknown> = {};
      settingsRes.settings.forEach((s) => {
        next[s.key] = s.value;
      });
      setValues(next);
      setEffectivePort(settingsRes.effective_port);
      setStats(statsRes);
      setDirty(new Set());
      setError("");
    } catch (err) {
      if (requestID !== loadRequest.current) return;
      setError(err instanceof ApiError ? err.message : "读取后台配置失败");
    } finally {
      if (requestID === loadRequest.current) setLoading(false);
    }
  }, [current, profileId]);

  useEffect(() => {
    load();
  }, [load]);

  const isAdmin = current?.account.is_admin === true;
  useDocumentTitle("全站设置");

  const heat = useMemo(() => {
    const raw = values.heat_weights;
    const obj = (raw && typeof raw === "object" ? raw : {}) as Record<string, unknown>;
    const out: Record<string, number> = {};
    heatKeys.forEach((k) => {
      out[k] = obj[k] === undefined || obj[k] === null ? heatDefaults[k] : Number(obj[k]);
    });
    return out;
  }, [values.heat_weights]);

  if (!isAdmin) {
    return (
      <div className="empty-page">
        <div>
          <h1>这里不对外开放</h1>
          <p>全站设置只对管理员可见。</p>
          <Link to="/" className="btn" style={{ marginTop: 20 }}>
            <ArrowLeft size={14} strokeWidth={1.7} />
            回首页
          </Link>
        </div>
      </div>
    );
  }

  function update(key: string, value: unknown) {
    setValues((prev) => ({ ...prev, [key]: value }));
    setDirty((prev) => new Set(prev).add(key));
  }

  async function save() {
    if (!current || saveBusy.current) return;
    setError("");
    const updates: Record<string, unknown> = {};
    for (const key of dirty) {
      let value = values[key];
      if (key === "heat_weights") {
        value = heat;
      }
      if (key === "default_profile_template") {
        if (typeof value === "string") {
          try {
            value = JSON.parse(value);
          } catch {
            setError("默认主页模板不是合法 JSON");
            return;
          }
        }
      }
      if (key === "audit_log_retention_days" && value === "") {
        value = null;
      }
      updates[key] = value;
    }
    if (Object.keys(updates).length === 0) return;
    saveBusy.current = true;
    setBusy(true);
    try {
      await request("/api/admin/settings", {
        method: "PATCH",
        token: current.token,
        profileId,
        body: updates,
      });
      setDirty(new Set());
      toast.show("全站设置已保存");
      await load();
      await reloadSite();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败");
    } finally {
      saveBusy.current = false;
      setBusy(false);
    }
  }

  return (
    <div>
      {toast.node}
      <div className="page-head">
        <div>
          <span className="kicker">后台 / 全站</span>
          <h1>全站设置</h1>
          <p className="sub">
            一个页面管完。会改动进程的项单独标出来；数据库里的值先存，重启后才算数。
          </p>
        </div>
        <div className="head-meta">
          <Link to="/admin" className="btn">
            用户 / 稿件 / 评论
          </Link>
          <Link to="/" className="btn btn-quiet">
            <ArrowLeft size={14} strokeWidth={1.6} />
            返回站点
          </Link>
        </div>
      </div>

      {stats && (
        <div className="stat-strip">
          <div>
            <span className="kicker">账号</span>
            <strong className="num">{stats.accounts}</strong>
          </div>
          <div>
            <span className="kicker">画像</span>
            <strong className="num">{stats.profiles}</strong>
          </div>
          <div>
            <span className="kicker">稿件</span>
            <strong className="num">{stats.videos}</strong>
          </div>
          <div>
            <span className="kicker">评论</span>
            <strong className="num">{stats.comments}</strong>
          </div>
          <div>
            <span className="kicker">受阻流</span>
            <strong className="num">{stats.blocked_streams}</strong>
          </div>
          <div>
            <span className="kicker">受阻次数</span>
            <strong className="num">{stats.blocked_events}</strong>
          </div>
        </div>
      )}

      <div className="settings-layout" style={{ marginTop: 26 }}>
        <div className="settings-index" aria-hidden="true">
          <span className="kicker" style={{ padding: "0 0 8px 15px" }}>
            生效端口
          </span>
          <span className="num" style={{ padding: "0 0 0 15px", color: "var(--ink-2)" }}>
            {effectivePort ?? "—"}
          </span>
          <span className="kicker" style={{ padding: "14px 0 8px 15px" }}>
            待保存
          </span>
          <span className="num" style={{ padding: "0 0 0 15px", color: "var(--ink-2)" }}>
            {dirty.size}
          </span>
        </div>

        <div>
          {loading ? (
            <p className="muted">正在读取配置</p>
          ) : (
            <div>
              {schema.map((row) => (
                <div className="setting-row" key={row.key}>
                  <div>
                    <div className="label">
                      {row.label}
                      {row.key === "server_port" && (
                        <span className="tag" style={{ marginLeft: 8 }}>
                          需重启
                        </span>
                      )}
                    </div>
                    <p className="desc">{row.desc}</p>
                    {row.key === "server_port" && (
                      <p className="restart-note" style={{ marginTop: 8 }}>
                        <AlertTriangle size={13} strokeWidth={1.7} />
                        当前进程端口 {effectivePort ?? "—"}，数据库待生效值{" "}
                        {String(values.server_port ?? "—")}
                      </p>
                    )}
                  </div>
                  <div className="control">
                    {row.type === "text" && (
                      <input
                        className="input"
                        value={String(values[row.key] ?? "")}
                        aria-label={row.label}
                        onChange={(e) => update(row.key, e.target.value)}
                      />
                    )}
                    {row.type === "bool" && (
                      <div className="control inline">
                        <button
                          className="switch"
                          data-on={values[row.key] === true}
                          role="switch"
                          aria-checked={values[row.key] === true}
                          aria-label={row.label}
                          onClick={() => update(row.key, values[row.key] !== true)}
                        />
                      </div>
                    )}
                    {(row.type === "number" || row.type === "nullable-number") && (
                      <input
                        className="input"
                        type="number"
                        value={values[row.key] === null ? "" : String(values[row.key] ?? "")}
                        placeholder={row.type === "nullable-number" ? "留空为永久" : undefined}
                        aria-label={row.label}
                        onChange={(e) =>
                          update(
                            row.key,
                            e.target.value === "" ? null : Number(e.target.value),
                          )
                        }
                      />
                    )}
                    {row.type === "heat" && (
                      <div className="heat-grid">
                        {heatKeys.map((k) => (
                          <label key={k}>
                            <span>{heatLabels[k]}</span>
                            <input
                              className="input"
                              type="number"
                              step="0.1"
                              value={heat[k]}
                              onChange={(e) =>
                                update("heat_weights", {
                                  ...heat,
                                  [k]: Number(e.target.value),
                                })
                              }
                            />
                          </label>
                        ))}
                      </div>
                    )}
                    {row.type === "json" && (
                      <textarea
                        className="textarea"
                        rows={5}
                        value={
                          typeof values[row.key] === "string"
                            ? (values[row.key] as string)
                            : JSON.stringify(values[row.key] ?? {}, null, 2)
                        }
                        aria-label={row.label}
                        onChange={(e) => update(row.key, e.target.value)}
                      />
                    )}
                  </div>
                </div>
              ))}
              <ErrorLine>{error}</ErrorLine>
              <div className="admin-savebar">
                <span className="hint">
                  {dirty.size === 0 ? "没有待保存的改动" : `${dirty.size} 项未保存`}
                </span>
                <button className="btn btn-primary" disabled={busy || dirty.size === 0} onClick={save}>
                  <Save size={14} strokeWidth={1.7} />
                  {busy ? "保存中" : "保存改动"}
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
