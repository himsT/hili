import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import {
  ArrowLeft,
  ArrowRight,
  CalendarClock,
  FileText,
  Image,
  ShieldCheck,
} from "lucide-react";
import { ApiError, request, type Video } from "../lib/api";
import { useSession } from "../lib/session";
import { ErrorLine } from "../components/ui";

type PostType = "text" | "image_text";

export default function PublishPost() {
  const { current, profileId } = useSession();
  const navigate = useNavigate();
  const [type, setType] = useState<PostType>("text");
  const [title, setTitle] = useState("");
  const [cover, setCover] = useState("");
  const [description, setDescription] = useState("");
  const [body, setBody] = useState("");
  const [publishAt, setPublishAt] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<Video | null>(null);

  if (!current) return null;

  function reset() {
    setResult(null);
    setTitle("");
    setCover("");
    setDescription("");
    setBody("");
    setPublishAt("");
    setError("");
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!title.trim()) {
      setError("标题还没写");
      return;
    }
    if (!body.trim()) {
      setError("正文还没写");
      return;
    }
    if (type === "image_text" && !cover.trim()) {
      setError("图文稿需要一个封面地址");
      return;
    }
    setBusy(true);
    try {
      const payload: Record<string, unknown> = {
        content_type: type,
        title: title.trim(),
        body_md: body,
        cover_url: cover.trim(),
        description: description.trim(),
      };
      if (publishAt) payload.publish_at = new Date(publishAt).toISOString();
      const data = await request<{ video: Video }>("/api/posts", {
        method: "POST",
        token: current!.token,
        profileId,
        body: payload,
      });
      setResult(data.video);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "发布失败，请稍后再试");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      <div className="page-head">
        <div>
          <span className="kicker">投稿 / 文字与图文</span>
          <h1>写一篇，直接发</h1>
          <p className="sub">
            正文用 Markdown 写。发布后由服务器渲染并过滤，原始 HTML 不会进页面，脚本和危险链接会被丢掉。
          </p>
        </div>
        <div className="head-meta">
          <Link to="/publish" className="btn btn-quiet">
            <ArrowLeft size={14} strokeWidth={1.7} />
            发视频链接
          </Link>
        </div>
      </div>

      <div className="publish-grid">
        <form className="publish-form" onSubmit={submit}>
          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">01 / 稿件类型</span>
              <span className="hint">文字稿只有正文，图文稿带封面</span>
            </div>
            <div className="type-switch" role="radiogroup" aria-label="稿件类型">
              <button
                type="button"
                role="radio"
                aria-checked={type === "text"}
                data-active={type === "text"}
                onClick={() => setType("text")}
              >
                <FileText size={17} strokeWidth={1.7} />
                <span>文字稿</span>
                <small>标题加正文</small>
              </button>
              <button
                type="button"
                role="radio"
                aria-checked={type === "image_text"}
                data-active={type === "image_text"}
                onClick={() => setType("image_text")}
              >
                <Image size={17} strokeWidth={1.7} />
                <span>图文稿</span>
                <small>封面加图文正文</small>
              </button>
            </div>
          </section>

          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">02 / 内容</span>
              <span className="hint">标题最多 120 字，正文最多 100KB</span>
            </div>
            <div className="publish-fields">
              <div className="field">
                <label htmlFor="post-title">标题</label>
                <input
                  id="post-title"
                  className="input input-lead"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  placeholder="一句话说清这篇写什么"
                  maxLength={120}
                  autoFocus
                />
              </div>
              {type === "image_text" && (
                <div className="field">
                  <label htmlFor="post-cover">封面地址</label>
                  <input
                    id="post-cover"
                    className="input"
                    value={cover}
                    onChange={(e) => setCover(e.target.value)}
                    placeholder="https://..."
                  />
                  <span className="hint">卡片和详情页顶部用这张图，必须是 http/https 外链。</span>
                </div>
              )}
              <div className="field">
                <label htmlFor="post-desc">简介</label>
                <textarea
                  id="post-desc"
                  className="textarea"
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  placeholder="选填，列表页和分享时用"
                  rows={2}
                  maxLength={300}
                />
              </div>
              <div className="field">
                <label htmlFor="post-body">正文</label>
                <textarea
                  id="post-body"
                  className="textarea textarea-mono"
                  value={body}
                  onChange={(e) => setBody(e.target.value)}
                  placeholder={"## 小标题\n\n正文段落。\n\n- 列表项\n- 列表项\n\n> 引用\n\n```\n代码块\n```"}
                  rows={16}
                />
                <span className="hint">
                  支持标题、列表、引用、代码、表格和图片。图片也用外链，例如 `![说明](https://...)`。
                </span>
              </div>
            </div>
          </section>

          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">03 / 发布时间</span>
              <span className="hint">留空立即发布</span>
            </div>
            <div className="field" style={{ maxWidth: 300 }}>
              <label htmlFor="post-time">定时发布</label>
              <div className="input-affix">
                <input
                  id="post-time"
                  className="input"
                  type="datetime-local"
                  value={publishAt}
                  onChange={(e) => setPublishAt(e.target.value)}
                />
                <CalendarClock size={16} strokeWidth={1.6} />
              </div>
            </div>
          </section>

          <ErrorLine>{error}</ErrorLine>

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
                <button type="button" className="btn" onClick={reset}>
                  再写一篇
                </button>
              </div>
            </div>
          )}

          <div className="publish-actions">
            <span className="hint">
              {type === "text" ? "文字稿发布后出现在首页和你的空间。" : "图文稿会带封面卡片。"}
            </span>
            <button className="btn btn-primary" disabled={busy}>
              {busy ? "正在发布" : "发布"}
              {!busy && <ArrowRight size={15} strokeWidth={1.8} />}
            </button>
          </div>
        </form>

        <aside className="publish-aside">
          <div className="aside-note">
            <ShieldCheck size={16} strokeWidth={1.6} />
            <div>
              <strong>渲染在服务端</strong>
              <p>Markdown 先转成 HTML，再按白名单过滤。脚本、内联事件和 javascript: 链接都不会留下。</p>
            </div>
          </div>
          <div className="aside-note">
            <FileText size={16} strokeWidth={1.6} />
            <div>
              <strong>原文不动</strong>
              <p>正文按你写的原样存起来，详情页每次读取时渲染，改样式不影响内容。</p>
            </div>
          </div>
          <div className="aside-note">
            <Image size={16} strokeWidth={1.6} />
            <div>
              <strong>图片走外链</strong>
              <p>本站不储存媒体文件。封面和正文图片都指向外部地址，失效时只剩文字。</p>
            </div>
          </div>
        </aside>
      </div>
    </div>
  );
}
