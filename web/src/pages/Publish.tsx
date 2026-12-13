import { useState, type FormEvent } from "react";
import { useNavigate } from "react-router-dom";
import { ArrowRight, CalendarClock, Info, Link2, ShieldCheck } from "lucide-react";
import { ApiError, request, type Video } from "../lib/api";
import { useSession } from "../lib/session";
import { ErrorLine } from "../components/ui";

export default function Publish() {
  const { current, profileId } = useSession();
  const navigate = useNavigate();
  const [url, setUrl] = useState("");
  const [title, setTitle] = useState("");
  const [cover, setCover] = useState("");
  const [description, setDescription] = useState("");
  const [author, setAuthor] = useState("");
  const [publishAt, setPublishAt] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<Video | null>(null);

  if (!current) return null;

  function optional(value: string): string | undefined {
    return value.trim() === "" ? undefined : value.trim();
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!url.trim()) {
      setError("先放一条源链接");
      return;
    }
    setBusy(true);
    try {
      const body: Record<string, unknown> = { url: url.trim() };
      if (optional(title)) body.title = title.trim();
      if (optional(cover)) body.cover_url = cover.trim();
      if (optional(description)) body.description = description.trim();
      if (optional(author)) body.author_name = author.trim();
      if (publishAt) body.publish_at = new Date(publishAt).toISOString();

      const data = await request<{ video: Video }>("/api/videos", {
        method: "POST",
        token: current!.token,
        profileId,
        body,
      });
      setResult(data.video);
    } catch (err) {
      if (err instanceof ApiError && err.code === "already_published") {
        setError("这条稿件已经在站里了，直接去看详情。");
      } else {
        setError(err instanceof ApiError ? err.message : "解析失败，请稍后再试");
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      <div className="page-head">
        <div>
          <span className="kicker">投稿 / 新稿件</span>
          <h1>放一条链接进来</h1>
          <p className="sub">
            平台不接收文件上传。视频、封面、作者信息都从源站解析；没有改动的字段直接沿用源值。
          </p>
        </div>
        <div className="head-meta">
          <span className="tag tag-source">源平台只读</span>
        </div>
      </div>

      <div className="publish-grid">
        <form className="publish-form" onSubmit={submit}>
          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">01 / 源链接</span>
              <span className="hint">支持 yt-dlp 覆盖的站点</span>
            </div>
            <div className="field">
              <label htmlFor="source-url">视频地址</label>
              <div className="input-affix">
                <input
                  id="source-url"
                  className="input input-lead"
                  value={url}
                  onChange={(e) => setUrl(e.target.value)}
                  placeholder="https://www.bilibili.com/video/BV..."
                  autoFocus
                />
                <Link2 size={16} strokeWidth={1.6} />
              </div>
              <span className="hint">
                只接受 http/https 公网地址。回环、私有网段和带账号密码的链接会被拒绝。
              </span>
            </div>
          </section>

          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">02 / 覆盖字段</span>
              <span className="hint">留空就用源站的值</span>
            </div>
            <div className="publish-fields">
              <div className="field">
                <label htmlFor="pub-title">标题</label>
                <input
                  id="pub-title"
                  className="input"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  placeholder="源站标题"
                />
              </div>
              <div className="field">
                <label htmlFor="pub-cover">封面地址</label>
                <input
                  id="pub-cover"
                  className="input"
                  value={cover}
                  onChange={(e) => setCover(e.target.value)}
                  placeholder="https://..."
                />
              </div>
              <div className="field">
                <label htmlFor="pub-author">作者名</label>
                <input
                  id="pub-author"
                  className="input"
                  value={author}
                  onChange={(e) => setAuthor(e.target.value)}
                  placeholder="源站作者名"
                />
              </div>
              <div className="field">
                <label htmlFor="pub-desc">简介</label>
                <textarea
                  id="pub-desc"
                  className="textarea"
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  placeholder="源站简介"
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

          <ErrorLine>{error}</ErrorLine>

          {result && (
            <div className="publish-result">
              <span className="kicker">已入库</span>
              <strong>{result.title}</strong>
              <span className="num">稿件 #{result.id}</span>
              <div style={{ display: "flex", gap: 8, marginTop: 12, flexWrap: "wrap" }}>
                <button
                  type="button"
                  className="btn btn-primary"
                  onClick={() => navigate(`/v/${result.id}`)}
                >
                  打开详情
                  <ArrowRight size={15} strokeWidth={1.8} />
                </button>
                <button
                  type="button"
                  className="btn"
                  onClick={() => {
                    setResult(null);
                    setUrl("");
                    setTitle("");
                    setCover("");
                    setDescription("");
                    setAuthor("");
                    setPublishAt("");
                  }}
                >
                  再发一条
                </button>
              </div>
            </div>
          )}

          <div className="publish-actions">
            <span className="hint">解析通常几秒，慢源最多 20 秒。失败不会留下半条稿件。</span>
            <button className="btn btn-primary" disabled={busy}>
              {busy ? "正在解析源站" : "解析并发布"}
              {!busy && <ArrowRight size={15} strokeWidth={1.8} />}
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
              <strong>重复链接会被拦下</strong>
              <p>同一个源站视频只允许一条稿件。重复提交会返回已有稿件的编号。</p>
            </div>
          </div>
          <div className="aside-note">
            <Link2 size={16} strokeWidth={1.6} />
            <div>
              <strong>播放走本站代理</strong>
              <p>清单与流地址指向本站，源站直链不会出现在页面里。Cookie 和登录信息不会被转发。</p>
            </div>
          </div>
        </aside>
      </div>
    </div>
  );
}
