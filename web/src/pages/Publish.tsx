import { useRef, useState, type FormEvent } from "react";
import { useNavigate, Link } from "react-router-dom";
import {
  ArrowRight,
  CalendarClock,
  Check,
  FileText,
  Link2,
  Loader2,
  RotateCcw,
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
import { useDocumentTitle } from "../lib/title";

const parseMessages: Record<string, string> = {
  unsafe_url: "这个链接不允许解析，换一条公开的源链接",
  playlist: "暂不支持合集，请换成单个视频链接",
  no_formats: "没有找到可播放的清晰度，点击“重试解析”再试一次",
  parse_timeout: "源站响应超时，稍后再试",
  parsing_disabled: "本站暂时关闭了源解析",
  parse_failed: "解析失败，源站可能暂时不可用",
  invalid: "链接无效，检查后再试",
};

function parseErrorMessage(err: unknown) {
  if (err instanceof ApiError) {
    return parseMessages[err.code] ?? err.message;
  }
  return "解析失败，请稍后再试";
}

export default function Publish() {
  useDocumentTitle("发布视频");
  const { current, profileId, site } = useSession();
  const navigate = useNavigate();
  const [url, setUrl] = useState("");
  const [preview, setPreview] = useState<SourcePreview | null>(null);
  const [title, setTitle] = useState("");
  const [cover, setCover] = useState("");
  const [description, setDescription] = useState("");
  const [author, setAuthor] = useState("");
  const [tags, setTags] = useState("");
  const [publishAt, setPublishAt] = useState("");
  const [parsing, setParsing] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [parseError, setParseError] = useState("");
  const [publishError, setPublishError] = useState("");
  const [result, setResult] = useState<Video | null>(null);
  const parseRequest = useRef(0);
  const parseURLRef = useRef(url);
  parseURLRef.current = url;
  const publishBusy = useRef(false);
  const parsingDisabled = site?.parsing_enabled === false;

  if (!current) return null;

  function clearPreview() {
    setPreview(null);
    setTitle("");
    setCover("");
    setDescription("");
    setAuthor("");
  }

  function changeURL(value: string) {
    parseRequest.current += 1;
    setParsing(false);
    setUrl(value);
    if (preview) clearPreview();
    setParseError("");
    setPublishError("");
  }

  async function parse() {
    if (publishing || parsingDisabled) return;
    setParseError("");
    setPublishError("");
    const requestedURL = url.trim();
    if (!requestedURL) {
      setParseError("先放一条源链接");
      return;
    }
    const requestID = ++parseRequest.current;
    setParsing(true);
    try {
      const data = await request<SourcePreview>("/api/videos/parse", {
        method: "POST",
        token: current!.token,
        body: { url: requestedURL },
      });
      if (requestID !== parseRequest.current || parseURLRef.current.trim() !== requestedURL) return;
      setPreview(data);
      setTitle(data.title);
      setCover(data.cover_url);
      setDescription(data.description);
      setAuthor(data.author_name);
    } catch (err) {
      if (requestID !== parseRequest.current || parseURLRef.current.trim() !== requestedURL) return;
      setPreview(null);
      setParseError(parseErrorMessage(err));
    } finally {
      if (requestID === parseRequest.current) setParsing(false);
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (publishing || parsing || publishBusy.current) return;
    if (!preview) {
      setPublishError("先解析链接，确认信息后再发布");
      return;
    }
    publishBusy.current = true;
    setPublishError("");
    setPublishing(true);
    try {
      const body: Record<string, unknown> = {
        parse_id: preview.parse_id,
        title: title.trim(),
        cover_url: cover.trim(),
        description: description.trim(),
        author_name: author.trim(),
        tags: tags
          .split(/[,，]/)
          .map((item) => item.trim())
          .filter(Boolean),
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
      publishBusy.current = false;
      setPublishing(false);
    }
  }

  function resetAll() {
    parseRequest.current += 1;
    setParsing(false);
    setResult(null);
    setUrl("");
    clearPreview();
    setTags("");
    setPublishAt("");
    setParseError("");
    setPublishError("");
  }

  return (
    <div>
      <div className="page-head">
        <div>
          <span className="kicker">投稿</span>
          <h1>发布视频</h1>
          <p className="sub">粘贴源站链接，解析后确认信息再发布。</p>
        </div>
        <div className="head-meta">
          <Link to="/publish/post" className="btn btn-quiet">
            <FileText size={14} strokeWidth={1.7} />
            写文字或图文
          </Link>
        </div>
      </div>

      <div className="publish-grid single">
        <form className="publish-form" onSubmit={submit}>
          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">源链接</span>
            </div>
            {parsingDisabled && (
              <p className="hint" role="status">
                本站暂时关闭了源解析，暂时不能发布视频。文字稿和图文稿仍可正常发布。
              </p>
            )}
            <div className="field">
              <label htmlFor="source-url">视频地址</label>
              <div className="parse-row">
                <div className="input-affix" style={{ flex: 1 }}>
                  <input
                    id="source-url"
                    className="input input-lead"
                    value={url}
                    disabled={publishing || parsingDisabled}
                    onChange={(e) => changeURL(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") {
                        e.preventDefault();
                        if (!publishing && !parsingDisabled) parse();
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
                  disabled={parsing || publishing || parsingDisabled || !url.trim()}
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
            </div>

            {parseError && <p className="error-text">{parseError}</p>}

            {preview && (
              <div className="parse-preview">
                <div className="parse-thumb">
                  {preview.cover_url ? (
                    <img
                      src={preview.cover_url}
                      alt=""
                      decoding="async"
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
              <span className="kicker">稿件信息</span>
              {preview && <span className="hint">已自动填入，可修改</span>}
            </div>
            <div className="publish-fields">
              <div className="field">
                <label htmlFor="pub-title">标题</label>
                <input
                  id="pub-title"
                  className="input"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  maxLength={200}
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
                  maxLength={2048}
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
                  maxLength={100}
                  placeholder="解析后自动填入"
                  disabled={!preview}
                />
              </div>
              <div className="field">
                <label htmlFor="pub-tags">标签</label>
                <input
                  id="pub-tags"
                  className="input"
                  value={tags}
                  onChange={(e) => setTags(e.target.value)}
                  maxLength={240}
                  placeholder="用逗号分隔，最多 10 个"
                  disabled={!preview}
                />
              </div>
              <div className="field">
                <div className="auth-label-row">
                  <label htmlFor="pub-desc">简介</label>
                  <span className="hint">{description.length} / 5000</span>
                </div>
                <textarea
                  id="pub-desc"
                  className="textarea"
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  maxLength={5000}
                  placeholder="解析后自动填入"
                  disabled={!preview}
                  rows={4}
                />
              </div>
            </div>
          </section>

          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">发布时间</span>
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
            </div>
          </section>

          <ErrorLine>{publishError}</ErrorLine>

          {result && (
            <div className="publish-result">
              <span className="kicker">已发布</span>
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
            <button className="btn btn-primary" disabled={!preview || publishing || parsing}>
              {publishing ? "正在发布" : "发布"}
              {!publishing && <ArrowRight size={15} strokeWidth={1.8} />}
            </button>
          </div>
        </form>

      </div>
    </div>
  );
}
