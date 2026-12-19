import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import {
  ArrowLeft,
  ArrowRight,
  CalendarClock,
  FileText,
  Image,
} from "lucide-react";
import { ApiError, request, type Video } from "../lib/api";
import { useSession } from "../lib/session";
import { ErrorLine } from "../components/ui";
import { useDocumentTitle } from "../lib/title";

type PostType = "text" | "image_text";

type PostDraft = {
  id: number;
  content_type: PostType;
  title: string;
  body_md: string;
  cover_url: string;
  description: string;
  publish_at: string | null;
};

function toLocalInput(value: string) {
  const d = new Date(value);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export default function PublishPost() {
  useDocumentTitle("发布文字或图文");
  const { current, profileId } = useSession();
  const navigate = useNavigate();
  const { id } = useParams();
  const parsedEditID = id ? Number(id) : null;
  const editID =
    parsedEditID !== null && Number.isInteger(parsedEditID) && parsedEditID > 0
      ? parsedEditID
      : null;
  const invalidEditID = id !== undefined && editID === null;
  const [type, setType] = useState<PostType>("text");
  const [title, setTitle] = useState("");
  const [cover, setCover] = useState("");
  const [description, setDescription] = useState("");
  const [body, setBody] = useState("");
  const [publishAt, setPublishAt] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<Video | null>(null);
  const [loading, setLoading] = useState(editID !== null || invalidEditID);
  const [loadError, setLoadError] = useState("");
  const submitBusy = useRef(false);

  useEffect(() => {
    if (invalidEditID) {
      setLoading(false);
      setLoadError("稿件 ID 无效");
      return;
    }
    if (!editID || !current) return;
    let alive = true;
    setLoading(true);
    request<{ post: PostDraft }>(`/api/posts/${editID}`, {
      token: current.token,
      profileId,
    })
      .then((data) => {
        if (!alive) return;
        const post = data.post;
        setType(post.content_type);
        setTitle(post.title);
        setBody(post.body_md);
        setCover(post.cover_url ?? "");
        setDescription(post.description ?? "");
        setPublishAt(post.publish_at ? toLocalInput(post.publish_at) : "");
        setLoadError("");
      })
      .catch((err) => {
        if (alive) setLoadError(err instanceof ApiError ? err.message : "读取稿件失败");
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [editID, invalidEditID, current, profileId]);

  if (!current) return null;

  function onTypeKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (editID !== null || !["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"].includes(e.key)) return;
    e.preventDefault();
    const next: PostType = type === "text" ? "image_text" : "text";
    setType(next);
    const buttons = e.currentTarget.querySelectorAll<HTMLButtonElement>('[role="radio"]');
    buttons[next === "text" ? 0 : 1]?.focus();
  }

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
    if (submitBusy.current) return;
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
    submitBusy.current = true;
    setBusy(true);
    try {
      const payload: Record<string, unknown> = {
        title: title.trim(),
        body_md: body,
        cover_url: cover.trim(),
        description: description.trim(),
      };
      if (!editID) payload.content_type = type;
      if (publishAt) payload.publish_at = new Date(publishAt).toISOString();
      const data = await request<{ video: Video }>(
        editID ? `/api/posts/${editID}` : "/api/posts",
        {
          method: editID ? "PATCH" : "POST",
          token: current!.token,
          profileId,
          body: payload,
        },
      );
      setResult(data.video);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : editID ? "保存失败，请稍后再试" : "发布失败，请稍后再试");
    } finally {
      submitBusy.current = false;
      setBusy(false);
    }
  }

  if (loading) {
    return (
      <div>
        <div className="page-head">
          <div>
            <span className="kicker">投稿</span>
            <h1>编辑文字或图文</h1>
          </div>
        </div>
        <p className="hint">正在读取稿件</p>
      </div>
    );
  }

  if (loadError) {
    return (
      <div>
        <div className="page-head">
          <div>
            <span className="kicker">投稿</span>
            <h1>编辑文字或图文</h1>
          </div>
        </div>
        <ErrorLine>{loadError}</ErrorLine>
        <p>
          <Link to={invalidEditID ? "/publish/post" : `/v/${editID}`} className="btn btn-quiet">
            <ArrowLeft size={14} strokeWidth={1.7} />
            {invalidEditID ? "去写一篇" : "返回详情"}
          </Link>
        </p>
      </div>
    );
  }

  return (
    <div>
      <div className="page-head">
        <div>
          <span className="kicker">投稿</span>
          <h1>{editID ? "编辑文字或图文" : "发布文字或图文"}</h1>
          <p className="sub">
            {editID ? "保存后详情会按新正文重新渲染。" : "正文用 Markdown 写，发布后自动渲染。"}
          </p>
        </div>
        <div className="head-meta">
          <Link to="/publish" className="btn btn-quiet">
            <ArrowLeft size={14} strokeWidth={1.7} />
            发视频
          </Link>
        </div>
      </div>

      <div className="publish-grid single">
        <form className="publish-form" onSubmit={submit}>
          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">类型</span>
            </div>
            {editID && <p className="hint">类型发布后不能改。</p>}
            <div className="type-switch" role="radiogroup" aria-label="稿件类型" onKeyDown={onTypeKeyDown}>
              <button
                type="button"
                role="radio"
                aria-checked={type === "text"}
                data-active={type === "text"}
                tabIndex={type === "text" ? 0 : -1}
                disabled={editID !== null}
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
                tabIndex={type === "image_text" ? 0 : -1}
                disabled={editID !== null}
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
              <span className="kicker">内容</span>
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
                <span className="hint">支持 Markdown 和外部图片。</span>
              </div>
            </div>
          </section>

          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">发布时间</span>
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
              <span className="kicker">{editID ? "已保存" : "已发布"}</span>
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
                {editID ? (
                  <button type="button" className="btn" onClick={() => setResult(null)}>
                    继续编辑
                  </button>
                ) : (
                  <button type="button" className="btn" onClick={reset}>
                    再写一篇
                  </button>
                )}
              </div>
            </div>
          )}

          <div className="publish-actions">
            <button className="btn btn-primary" disabled={busy}>
              {busy ? (editID ? "正在保存" : "正在发布") : editID ? "保存修改" : "发布"}
              {!busy && <ArrowRight size={15} strokeWidth={1.8} />}
            </button>
          </div>
        </form>

      </div>
    </div>
  );
}
