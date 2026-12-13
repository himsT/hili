import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { ArrowRight, ArrowUpRight, KeyRound, Layers, ShieldCheck } from "lucide-react";
import { request, type APIKeyInfo } from "../lib/api";
import { useSession } from "../lib/session";

export default function Home() {
  const { current, site, activeProfile, profileId, selectProfile } = useSession();
  const [keys, setKeys] = useState<APIKeyInfo[]>([]);

  useEffect(() => {
    if (!current) return;
    let alive = true;
    request<{ keys: APIKeyInfo[] }>("/api/me/keys", {
      token: current.token,
      profileId,
    })
      .then((data) => {
        if (alive) setKeys(data.keys);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [current, profileId]);

  if (!current) return null;
  const readyKeys = keys.filter((k) => k.present).length;
  const profiles = current.profiles;

  return (
    <>
      <div className="page-head">
        <div>
          <span className="kicker">首页 / 推荐</span>
          <h1>今天看什么</h1>
          <p className="sub">
            {site?.personalized_feed_enabled
              ? `推荐按“${activeProfile?.name ?? "默认"}”这个画像积累。换画像等于换一条推荐线。`
              : "个性化推荐已关闭。首页会退回全站热门，不按画像排序。"}
          </p>
        </div>
        <div className="head-meta">
          <span className="tag tag-local">本地</span>
          <span className="tag tag-source">源平台</span>
        </div>
      </div>

      <div className="home-grid">
        <section>
          <div className="feed-tabs">
            <span className="feed-tab" data-active="true">
              推荐
            </span>
            <span className="feed-tab" title="接入稿件后开放">
              最新
            </span>
            <span className="feed-tab" title="接入稿件后开放">
              排行
            </span>
          </div>

          <div className="feed-empty">
            <div className="feed-empty-inner">
              <span className="kicker">暂无稿件</span>
              <h2 style={{ marginTop: 10 }}>还没有画面</h2>
              <p>
                解析层、发布页和详情页已经接上。放一条源链接进来，平台解析、入库，
                播放走本站代理。播放器还在做，DASH 稿件先能看清单和统计。
              </p>
              <div
                style={{
                  display: "flex",
                  gap: 8,
                  justifyContent: "center",
                  flexWrap: "wrap",
                  marginTop: 22,
                }}
              >
                <Link to="/publish" className="btn btn-primary">
                  发布第一条稿件
                  <ArrowRight size={15} strokeWidth={1.8} />
                </Link>
                <Link to="/settings#api" className="btn">
                  配置 API
                </Link>
              </div>
            </div>
          </div>
        </section>

        <aside>
          <div className="side-block">
            <div className="side-title">
              <span className="kicker">当前画像</span>
              <Link to="/settings#profiles" className="kicker" style={{ color: "var(--ink-2)" }}>
                管理
              </Link>
            </div>
            <div className="profile-chip">
              <span className="dot" />
              <div>
                <strong>{activeProfile?.name ?? "默认"}</strong>
                <span>
                  {activeProfile?.is_default ? "默认画像 · 不可删除" : "独立推荐线"}
                </span>
              </div>
            </div>
            {profiles.length > 1 && (
              <div style={{ marginTop: 12 }}>
                <span className="kicker">切换</span>
                <div className="profile-switch">
                  {profiles.map((p) => (
                    <button
                      key={p.id}
                      className="profile-switch-item"
                      data-active={p.id === profileId}
                      onClick={() => selectProfile(p.id)}
                    >
                      <span>{p.name}</span>
                      <span className="num">{p.is_default ? "DEFAULT" : p.id.slice(0, 4)}</span>
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>

          <div className="side-block">
            <div className="side-title">
              <span className="kicker">账号</span>
              <span className="num" style={{ fontSize: 11, color: "var(--ink-3)" }}>
                UID {current.account.uid}
              </span>
            </div>
            <div className="side-row">
              <span>API 密钥</span>
              <span className="value">{readyKeys} / 2</span>
            </div>
            <div className="meter">
              <span style={{ width: `${(readyKeys / 2) * 100}%` }} />
            </div>
            <div className="side-row" style={{ marginTop: 10 }}>
              <span>账号角色</span>
              <span className="value">{current.account.is_admin ? "管理员" : "普通用户"}</span>
            </div>
            <div className="side-row">
              <span>注册时间</span>
              <span className="value">
                {new Date(current.account.created_at).toLocaleDateString("zh-CN")}
              </span>
            </div>
          </div>

          <div className="side-block">
            <div className="side-title">
              <span className="kicker">快捷入口</span>
            </div>
            <nav>
              <Link to="/publish" className="side-link">
                <span style={{ display: "flex", alignItems: "center", gap: 9 }}>
                  <ArrowUpRight size={15} strokeWidth={1.6} /> 发布新稿件
                </span>
                <ArrowUpRight size={14} strokeWidth={1.6} />
              </Link>
              <Link to="/settings#api" className="side-link">
                <span style={{ display: "flex", alignItems: "center", gap: 9 }}>
                  <KeyRound size={15} strokeWidth={1.6} /> 双密钥与调用
                </span>
                <ArrowUpRight size={14} strokeWidth={1.6} />
              </Link>
              <Link to="/settings#profiles" className="side-link">
                <span style={{ display: "flex", alignItems: "center", gap: 9 }}>
                  <Layers size={15} strokeWidth={1.6} /> 新建画像
                </span>
                <ArrowUpRight size={14} strokeWidth={1.6} />
              </Link>
              {current.account.is_admin && (
                <Link to="/admin/settings" className="side-link">
                  <span style={{ display: "flex", alignItems: "center", gap: 9 }}>
                    <ShieldCheck size={15} strokeWidth={1.6} /> 全站设置
                  </span>
                  <ArrowUpRight size={14} strokeWidth={1.6} />
                </Link>
              )}
            </nav>
          </div>
        </aside>
      </div>
    </>
  );
}
