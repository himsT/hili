import { useEffect, useState } from "react";
import { Link, Navigate, useParams } from "react-router-dom";
import { ArrowLeft } from "lucide-react";
import { ApiError, request, type StatDay, type VideoStats } from "../lib/api";
import { useSession } from "../lib/session";
import { useDocumentTitle } from "../lib/title";
import { handleTabListKeys } from "../lib/tabs";
import { LoadError } from "../components/Feedback";

type Metric = "views" | "likes" | "comments" | "favorites" | "coins" | "shares";

const METRICS: [Metric, string][] = [
  ["views", "播放"],
  ["likes", "点赞"],
  ["comments", "评论"],
  ["favorites", "收藏"],
  ["coins", "投币"],
  ["shares", "转发"],
];

function heat(value: number): string {
  if (value >= 10000) return `${(value / 10000).toFixed(1)} 万`;
  return value.toLocaleString("zh-CN");
}

export default function Stats() {
  const { id } = useParams();
  const { current, profileId } = useSession();
  const [days, setDays] = useState(30);
  const [metric, setMetric] = useState<Metric>("views");
  const [activeDate, setActiveDate] = useState<string | null>(null);
  const [data, setData] = useState<VideoStats | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [reloadTick, setReloadTick] = useState(0);
  const token = current?.token;
  useDocumentTitle(data ? `稿件数据：${data.video.title}` : "稿件数据");

  useEffect(() => {
    if (!token) return;
    let alive = true;
    setLoading(true);
    setError("");
    request<VideoStats>(`/api/videos/${id}/stats?days=${days}`, {
      token,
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
  }, [id, days, token, profileId, reloadTick]);

  if (!current) {
    return <Navigate to={`/login?next=${encodeURIComponent(`/v/${id}/stats`)}`} replace />;
  }

  const totals = data?.totals;
  const metricLabel = METRICS.find(([key]) => key === metric)?.[1] ?? "播放";
  const valueOf = (day: StatDay) => day[metric];
  const dayList = data?.days ?? [];
  const peak = Math.max(1, ...dayList.map(valueOf));
  const activeDay = activeDate ? dayList.find((day) => day.date === activeDate) ?? null : null;
  const readoutValue = activeDay ? valueOf(activeDay) : Math.max(0, ...dayList.map(valueOf));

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
        <LoadError
          title="没能读到数据"
          message={error}
          onRetry={() => setReloadTick((v) => v + 1)}
        >
          <Link to={`/v/${id}`} className="btn">
            <ArrowLeft size={14} strokeWidth={1.7} />
            回稿件
          </Link>
        </LoadError>
      )}

      {loading && !data && !error && (
        <div className="stats-skeleton" role="status" aria-label="正在读取数据">
          <div className="stat-cards">
            {Array.from({ length: 6 }, (_, i) => (
              <div className="stat-card skeleton" key={i} aria-hidden="true">
                <i className="sk-bar sk-bar-label" />
                <i className="sk-bar sk-bar-value" />
              </div>
            ))}
          </div>
          <div className="stats-chart chart-skeleton" aria-hidden="true">
            <div className="chart-skeleton-head">
              <div>
                <i className="sk-bar sk-bar-label" />
                <i className="sk-bar sk-bar-short" />
              </div>
              <i className="sk-bar sk-bar-readout" />
            </div>
            <div className="chart-skeleton-bars">
              {[34, 52, 26, 68, 44, 72, 38, 60, 30, 76, 48, 66, 40, 58, 28, 70, 46, 62].map((h, i) => (
                <i key={i} style={{ height: `${h}%` }} />
              ))}
            </div>
          </div>
        </div>
      )}

      {!error && data && (
        <div className="stats-content" aria-busy={loading}>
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
                <span className="kicker">
                  {metricLabel}趋势
                  {loading && <span className="chart-updating">正在更新</span>}
                </span>
                <strong>近 {days} 天</strong>
              </div>
              <div className="chart-readout" aria-live="polite">
                <span className="hint">{activeDay ? activeDay.date : `单日最高`}</span>
                <strong className="num">{heat(readoutValue)}</strong>
                <span className="hint">{metricLabel}</span>
              </div>
            </div>
            <div className="chart-metrics" role="tablist" aria-label="统计指标" onKeyDown={handleTabListKeys}>
              {METRICS.map(([key, label]) => (
                <button
                  key={key}
                  type="button"
                  role="tab"
                  aria-selected={metric === key}
                  data-active={metric === key}
                  onClick={() => setMetric(key)}
                >
                  {label}
                </button>
              ))}
            </div>
            <div className="chart-bars" aria-label={`每日${metricLabel}量`}>
              {dayList.map((day, index) => {
                const value = valueOf(day);
                const active = activeDay?.date === day.date;
                return (
                  <button
                    type="button"
                    className="chart-bar"
                    key={day.date}
                    data-active={active}
                    title={`${day.date} · ${value} 次${metricLabel}`}
                    aria-label={`${day.date} ${metricLabel} ${value}`}
                    onMouseEnter={() => setActiveDate(day.date)}
                    onMouseLeave={() => setActiveDate(null)}
                    onFocus={() => setActiveDate(day.date)}
                    onBlur={() => setActiveDate(null)}
                  >
                    <i
                      style={{
                        height: value > 0 ? `${Math.max(2, (value / peak) * 100)}%` : "0",
                      }}
                    />
                    {(days === 7 || index % 5 === 0) && <span>{day.date.slice(5)}</span>}
                  </button>
                );
              })}
              {!loading && dayList.length === 0 && <p className="hint">还没有记录。</p>}
            </div>
          </section>
        </div>
      )}
    </>
  );
}
