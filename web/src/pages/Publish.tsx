import { useState, type FormEvent } from "react";
import { useNavigate, Link } from "react-router-dom";
import {
  ArrowRight,
  CalendarClock,
  Check,
  FileText,
  Info,
  Link2,
  Loader2,
  RotateCcw,
  ShieldCheck,
} from "lucide-react";
import {
  ApiError,
  request,
  type SourcePreview,
  type Video,
} from "../lib/api";
import { useSession } from "../lib/session";
import { ErrorLine } from "../components/ui";
import { formatCount, formatDuration, formatViews } from "../lib/format";

export default function Publish() {
  const { current, profileId } = useSession();
  const navigate = useNavigate();
  const [url, setUrl] = useState("");
  const [preview, setPreview] = useState<SourcePreview | null>(null);
  const [title, setTitle] = useState("");
  const [cover, setCover] = useState("");
  const [description, setDescription] = useState("");
  const [author, setAuthor] = useState("");
  const [publishAt, setPublishAt] = useState("");
  const [parsing, setParsing] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [parseError, setParseError] = useState("");
  const [publishError, setPublishError] = useState("");
  const [result, setResult] = useState<Video | null>(null);

  if (!current) return null;

  function clearPreview() {
    setPreview(null);
    setTitle("");
    setCover("");
    setDescription("");
    setAuthor("");
  }

  function changeURL(value: string) {
    setUrl(value);
    if (preview) clearPreview();
    setParseError("");
    setPublishError("");
  }

  async function parse() {
    setParseError("");
    setPublishError("");
    if (!url.trim()) {
      setParseError("先放一条源链接");
      return;
    }
    setParsing(true);
    try {
      const data = await request<SourcePreview>("/api/videos/parse", {
        method: "POST",
        token: current!.token,
        body: { url: url.trim() },
      });
      setPreview(data);
      setTitle(data.title);
      setCover(data.cover_url);
      setDescription(data.description);
      setAuthor(data.author_name);
    } catch (err) {
      setPreview(null);
      setParseError(err instanceof ApiError ? err.message : "解析失败，请稍后再试");
    } finally {
      setParsing(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!preview) {
      setPublishError("先解析链接，确认信息后再发布");
      return;
    }
    setPublishError("");
    setPublishing(true);
    try {
      const body: Record<string, unknown> = {
        parse_id: preview.parse_id,
        title: title.trim(),
        cover_url: cover.trim(),
        description: description.trim(),
        author_name: author.trim(),
      };
      if (publishAt) body.publish_at = new Date(publishAt).toISOString();

      const data = await request<{ video: Video }>("/api/videos", {
        method: "POST",
        token: current!.token,
        profileId,
        body,
      });
      setResult(data.video);
      setPreview(null);
    } catch (err) {
      if (err instanceof ApiError && err.code === "already_published") {
        setPublishError("这条稿件已经在站里了，直接去看详情。");
      } else {
        setPublishError(err instanceof ApiError ? err.message : "发布失败，请稍后再试");
      }
    } finally {
      setPublishing(false);
    }
  }

  function resetAll() {
    setResult(null);
    setUrl("");
    clearPreview();
    setPublishAt("");
    setParseError("");
    setPublishError("");
  }

  return (
    <div>
      <div className="page-head">
        <div>
          <span className="kicker">投稿 / 解析后再发</span>
          <h1>放一条链接进来</h1>
          <p className="sub">
            先解析源站，把拿到的标题、封面、简介、作者填进下面的字段。你改完再发布，源值仍然保留在快照里。
          </p>
        </div>
        <div className="head-meta">
          <span className="tag tag-source">源平台只读</span>
          <Link to="/publish/post" className="btn btn-quiet">
            <FileText size={14} strokeWidth={1.7} />
            写文字或图文
          </Link>
        </div>
      </div>

      <div className="publish-grid">
        <form className="publish-form" onSubmit={submit}>
          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">01 / 解析链接</span>
              <span className="hint">支持 yt-dlp 覆盖的站点</span>
            </div>
            <div className="field">
              <label htmlFor="source-url">视频地址</label>
              <div className="parse-row">
                <div className="input-affix" style={{ flex: 1 }}>
                  <input
                    id="source-url"
                    className="input input-lead"
                    value={url}
                    onChange={(e) => changeURL(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") {
                        e.preventDefault();
                        parse();
                      }
                    }}
                    placeholder="https://www.bilibili.com/video/BV..."
                    autoFocus
                  />
                  <Link2 size={16} strokeWidth={1.6} />
                </div>
                <button
                  type="button"
                  className="btn btn-primary"
                  onClick={parse}
                  disabled={parsing || !url.trim()}
                >
                  {parsing ? (
                    <Loader2 size={15} strokeWidth={1.8} className="spin" />
                  ) : preview ? (
                    <RotateCcw size={15} strokeWidth={1.8} />
                  ) : (
                    <Link2 size={15} strokeWidth={1.8} />
                  )}
                  {parsing ? "正在解析" : preview ? "重新解析" : "解析"}
                </button>
              </div>
              <span className="hint">
                只接受 http/https 公网地址。解析结果 10 分钟内有效，过期后重新解析。
              </span>
            </div>

            {parseError && <p className="error-text">{parseError}</p>}

            {preview && (
              <div className="parse-preview">
                <div className="parse-thumb">
                  {preview.cover_url ? (
                    <img
                      src={preview.cover_url}
                      alt=""
                      referrerPolicy="no-referrer"
                      onError={(e) => {
                        e.currentTarget.style.display = "none";
                      }}
                    />
                  ) : null}
                </div>
                <div className="parse-info">
                  <div className="parse-status">
                    <Check size={13} strokeWidth={2} />
                    已解析
                    <span className="tag tag-source">{preview.platform}</span>
                  </div>
                  <strong>{preview.title || "未命名稿件"}</strong>
                  <div className="parse-meta">
                    <span>{preview.author_name || "未知作者"}</span>
                    <span className="num">{formatDuration(preview.duration_seconds)}</span>
                    <span>{formatViews(preview.stats.view ?? 0)} 次播放</span>
                    <span>{formatCount(preview.stats.like)} 点赞</span>
                    <span>{formatCount(preview.stats.comment)} 评论</span>
                  </div>
                  <div className="parse-streams">
                    {preview.streams.map((s) => (
                      <span key={`${s.quality}-${s.mode}`} className="tag">
                        {s.quality} · {s.mode === "dash" ? "DASH" : "直链"}
                        {s.has_audio ? " + 音频" : ""}
                      </span>
                    ))}
                  </div>
                </div>
              </div>
            )}
          </section>

          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">02 / 覆盖字段</span>
              <span className="hint">
                {preview ? "已用源站信息填好，直接改" : "先解析链接"}
              </span>
            </div>
            <div className="publish-fields">
              <div className="field">
                <label htmlFor="pub-title">标题</label>
                <input
                  id="pub-title"
                  className="input"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  placeholder="解析后自动填入"
                  disabled={!preview}
                />
              </div>
              <div className="field">
                <label htmlFor="pub-cover">封面地址</label>
                <input
                  id="pub-cover"
                  className="input"
                  value={cover}
                  onChange={(e) => setCover(e.target.value)}
                  placeholder="解析后自动填入"
                  disabled={!preview}
                />
              </div>
              <div className="field">
                <label htmlFor="pub-author">作者名</label>
                <input
                  id="pub-author"
                  className="input"
                  value={author}
                  onChange={(e) => setAuthor(e.target.value)}
                  placeholder="解析后自动填入"
                  disabled={!preview}
                />
              </div>
              <div className="field">
                <label htmlFor="pub-desc">简介</label>
                <textarea
                  id="pub-desc"
                  className="textarea"
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  placeholder="解析后自动填入"
                  disabled={!preview}
                  rows={4}
                />
              </div>
            </div>
          </section>

          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">03 / 发布时间</span>
              <span className="hint">留空立即发布</span>
            </div>
            <div className="field" style={{ maxWidth: 300 }}>
              <label htmlFor="pub-time">定时发布</label>
              <div className="input-affix">
                <input
                  id="pub-time"
                  className="input"
                  type="datetime-local"
                  value={publishAt}
                  onChange={(e) => setPublishAt(e.target.value)}
                />
                <CalendarClock size={16} strokeWidth={1.6} />
              </div>
              <span className="hint">到期前公开详情返回 404，稿件不会提前露出来。</span>
            </div>
          </section>

          <ErrorLine>{publishError}</ErrorLine>

          {result && (
            <div className="publish-result">
              <span className="kicker">已入库</span>
              <strong>{result.title}</strong>
              <span className="num">稿件 #{result.id}</span>
              <div style={{ display: "flex", gap: 8, marginTop: 10, flexWrap: "wrap" }}>
                <button
                  type="button"
                  className="btn btn-primary"
                  onClick={() => navigate(`/v/${result.id}`)}
                >
                  打开详情
                  <ArrowRight size={15} strokeWidth={1.8} />
                </button>
                <button type="button" className="btn" onClick={resetAll}>
                  再发一条
                </button>
              </div>
            </div>
          )}

          <div className="publish-actions">
            <span className="hint">
              {preview ? "确认字段后发布，源值会保留在快照里。" : "解析完才能发布。"}
            </span>
            <button className="btn btn-primary" disabled={!preview || publishing || parsing}>
              {publishing ? "正在发布" : "发布"}
              {!publishing && <ArrowRight size={15} strokeWidth={1.8} />}
            </button>
          </div>
        </form>

        <aside className="publish-aside">
          <div className="aside-note">
            <ShieldCheck size={16} strokeWidth={1.6} />
            <div>
              <strong>源站不会被写入</strong>
              <p>收藏、点赞、评论只记在本站，不回写源平台，也不需要源平台账号。</p>
            </div>
          </div>
          <div className="aside-note">
            <Info size={16} strokeWidth={1.6} />
            <div>
              <strong>覆盖不改源值</strong>
              <p>标题、封面这些改的是本站展示值；详情页仍然能对照源站原来的信息。</p>
            </div>
          </div>
          <div className="aside-note">
            <Link2 size={16} strokeWidth={1.6} />
            <div>
              <strong>播放走本站代理</strong>
              <p>清单与流地址指向本站，源站直链不会出现在页面里。</p>
            </div>
          </div>
        </aside>
      </div>
    </div>
  );
}
