import { useEffect, useState } from "react";
import { Link, Navigate, useParams } from "react-router-dom";
import { ArrowLeft, BarChart3 } from "lucide-react";
import { ApiError, request, type VideoStats } from "../lib/api";
import { useSession } from "../lib/session";
import { useDocumentTitle } from "../lib/title";
import { handleTabListKeys } from "../lib/tabs";

function heat(value: number): string {
  if (value >= 10000) return `${(value / 10000).toFixed(1)} 万`;
  return value.toLocaleString("zh-CN");
}

export default function Stats() {
  const { id } = useParams();
  const { current, profileId } = useSession();
  const [days, setDays] = useState(30);
  const [data, setData] = useState<VideoStats | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  useDocumentTitle(data ? `稿件数据：${data.video.title}` : "稿件数据");

  useEffect(() => {
    if (!current) return;
    let alive = true;
    setLoading(true);
    request<VideoStats>(`/api/videos/${id}/stats?days=${days}`, {
      token: current.token,
      profileId,
    })
      .then((res) => {
        if (!alive) return;
        setData(res);
        setError("");
      })
      .catch((err) => {
        if (alive) setError(err instanceof ApiError ? err.message : "读取数据失败");
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [id, days, current, profileId]);

  if (!current) {
    return <Navigate to={`/login?next=${encodeURIComponent(`/v/${id}/stats`)}`} replace />;
  }

  const totals = data?.totals;
  const peak = Math.max(1, ...(data?.days.map((day) => day.views) ?? [0]));

  return (
    <>
      <div className="page-head">
        <div>
          <span className="kicker">数据</span>
          <h1>稿件数据</h1>
          <p className="sub">
            {data ? (
              <Link to={`/v/${data.video.id}`} className="stats-title-link">
                {data.video.title}
              </Link>
            ) : (
              "读取中"
            )}
            {data?.video.image_count ? ` · 正文图片 ${data.video.image_count} 张` : ""}
          </p>
        </div>
        <div className="head-meta">
          <div className="rank-switch" role="tablist" aria-label="统计范围" onKeyDown={handleTabListKeys}>
            <button
              role="tab"
              aria-selected={days === 7}
              data-active={days === 7}
              onClick={() => setDays(7)}
            >
              7 天
            </button>
            <button
              role="tab"
              aria-selected={days === 30}
              data-active={days === 30}
              onClick={() => setDays(30)}
            >
              30 天
            </button>
          </div>
        </div>
      </div>

      {error && (
        <div className="empty-block">
          <BarChart3 size={24} strokeWidth={1.5} />
          <h2>没能读到数据</h2>
          <p>{error}</p>
          <Link to={`/v/${id}`} className="btn" style={{ marginTop: 14 }}>
            <ArrowLeft size={14} strokeWidth={1.7} />
            回稿件
          </Link>
        </div>
      )}

      {!error && (
        <>
          <div className="stat-cards">
            {[
              ["播放", totals?.views ?? 0],
              ["点赞", totals?.likes ?? 0],
              ["评论", totals?.comments ?? 0],
              ["收藏", totals?.favorites ?? 0],
              ["投币", totals?.coins ?? 0],
              ["转发", totals?.shares ?? 0],
            ].map(([label, value]) => (
              <div className="stat-card" key={label}>
                <span>{label}</span>
                <strong className="num">{heat(Number(value))}</strong>
              </div>
            ))}
          </div>

          <section className="stats-chart">
            <div className="chart-head">
              <div>
                <span className="kicker">播放趋势</span>
                <strong>近 {days} 天</strong>
              </div>
              <span className="hint">单日最高 {heat(Math.max(0, ...(data?.days.map((d) => d.views) ?? [0])))}</span>
            </div>
            <div className="chart-bars" aria-label="每日播放量">
              {(data?.days ?? []).map((day, index) => (
                <div className="chart-bar" key={day.date} title={`${day.date} · ${day.views} 次播放`}>
                  <i
                    style={{
                      height: day.views > 0 ? `${Math.max(2, (day.views / peak) * 100)}%` : "0",
                    }}
                  />
                  {(days === 7 || index % 5 === 0) && <span>{day.date.slice(5)}</span>}
                </div>
              ))}
              {!loading && (data?.days.length ?? 0) === 0 && <p className="hint">还没有播放记录。</p>}
            </div>
          </section>
        </>
      )}

      {loading && <p className="hint" style={{ marginTop: 14 }}>正在读取</p>}
    </>
  );
}
