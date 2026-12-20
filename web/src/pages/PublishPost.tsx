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
import { FormSkeleton, LoadError } from "../components/Feedback";
import { useDocumentTitle } from "../lib/title";
import { handleTabListKeys } from "../lib/tabs";

type PostType = "text" | "image_text";

type PostDraft = {
  id: number;
  content_type: PostType;
  title: string;
  body_md: string;
  cover_url: string;
  description: string;
  tags: string[];
  publish_at: string | null;
};

type SavedPostDraft = {
  type: PostType;
  title: string;
  cover: string;
  description: string;
  tags: string;
  body: string;
  publishAt: string;
};

function draftKey(uid: number) {
  return `hili.post_draft.v1.${uid}`;
}

function loadPostDraft(uid: number): SavedPostDraft | null {
  try {
    const raw = localStorage.getItem(draftKey(uid));
    if (!raw) return null;
    const data = JSON.parse(raw) as Partial<SavedPostDraft> | null;
    if (!data || typeof data !== "object") return null;
    const type: PostType = data.type === "image_text" ? "image_text" : "text";
    return {
      type,
      title: typeof data.title === "string" ? data.title : "",
      cover: typeof data.cover === "string" ? data.cover : "",
      description: typeof data.description === "string" ? data.description : "",
      tags: typeof data.tags === "string" ? data.tags : "",
      body: typeof data.body === "string" ? data.body : "",
      publishAt: typeof data.publishAt === "string" ? data.publishAt : "",
    };
  } catch {
    return null;
  }
}

function clearPostDraft(uid: number) {
  try {
    localStorage.removeItem(draftKey(uid));
  } catch {
    // private mode may block storage
  }
}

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
  const [tags, setTags] = useState("");
  const [body, setBody] = useState("");
  const [publishAt, setPublishAt] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<Video | null>(null);
  const [loading, setLoading] = useState(editID !== null || invalidEditID);
  const [loadError, setLoadError] = useState("");
  const [loadTick, setLoadTick] = useState(0);
  const [draftReady, setDraftReady] = useState(false);
  const [draftRestored, setDraftRestored] = useState(false);
  const [editorTab, setEditorTab] = useState<"edit" | "preview">("edit");
  const [previewHTML, setPreviewHTML] = useState("");
  const [previewError, setPreviewError] = useState("");
  const [previewLoading, setPreviewLoading] = useState(false);
  const submitBusy = useRef(false);
  const draftOwnerRef = useRef(0);
  const previewSeq = useRef(0);

  useEffect(() => {
    if (editID !== null || invalidEditID || !current) return;
    const uid = current.account.uid;
    draftOwnerRef.current = 0;
    setDraftReady(false);
    setResult(null);
    setError("");
    const saved = loadPostDraft(uid);
    if (saved) {
      setType(saved.type);
      setTitle(saved.title);
      setCover(saved.cover);
      setDescription(saved.description);
      setTags(saved.tags);
      setBody(saved.body);
      setPublishAt(saved.publishAt);
      setDraftRestored(true);
    } else {
      setType("text");
      setTitle("");
      setCover("");
      setDescription("");
      setTags("");
      setBody("");
      setPublishAt("");
      setDraftRestored(false);
    }
    draftOwnerRef.current = uid;
    setDraftReady(true);
  }, [editID, invalidEditID, current]);

  useEffect(() => {
    if (editID !== null || invalidEditID || !current || !draftReady || result) return;
    const uid = current.account.uid;
    if (draftOwnerRef.current !== uid) return;
    const hasContent = Boolean(title || cover || description || body || publishAt);
    if (!hasContent) {
      clearPostDraft(uid);
      return;
    }
    try {
      localStorage.setItem(
        draftKey(uid),
        JSON.stringify({ type, title, cover, description, tags, body, publishAt }),
      );
    } catch {
      // quota or private mode; publishing still works without local draft
    }
  }, [editID, invalidEditID, current, draftReady, result, type, title, cover, description, tags, body, publishAt]);

  useEffect(() => {
    if (editorTab !== "preview" || !current) {
      previewSeq.current += 1;
      return;
    }
    const bodyText = body;
    if (!bodyText.trim()) {
      previewSeq.current += 1;
      setPreviewHTML("");
      setPreviewError("");
      setPreviewLoading(false);
      return;
    }
    let alive = true;
    const requestID = ++previewSeq.current;
    setPreviewLoading(true);
    setPreviewError("");
    const timer = window.setTimeout(() => {
      request<{ html: string; image_count: number }>("/api/posts/preview", {
        method: "POST",
        token: current.token,
        profileId,
        body: { body_md: bodyText },
      })
        .then((data) => {
          if (!alive || requestID !== previewSeq.current) return;
          setPreviewHTML(data.html ?? "");
          setPreviewError("");
        })
        .catch((err) => {
          if (!alive || requestID !== previewSeq.current) return;
          setPreviewHTML("");
          setPreviewError(err instanceof ApiError ? err.message : "预览生成失败");
        })
        .finally(() => {
          if (alive && requestID === previewSeq.current) setPreviewLoading(false);
        });
    }, 250);
    return () => {
      alive = false;
      window.clearTimeout(timer);
    };
  }, [editorTab, body, current, profileId]);

  useEffect(() => {
    if (invalidEditID) {
      setLoading(false);
      setLoadError("稿件 ID 无效");
      return;
    }
    if (!editID || !current) return;
    let alive = true;
    setLoading(true);
    setLoadError("");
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
        setTags((post.tags ?? []).join(","));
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
  }, [editID, invalidEditID, current, profileId, loadTick]);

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
    if (current && editID === null) clearPostDraft(current.account.uid);
    setResult(null);
    setType("text");
    setTitle("");
    setCover("");
    setDescription("");
    setTags("");
    setBody("");
    setPublishAt("");
    setError("");
    setDraftRestored(false);
  }

  function discardDraft() {
    if (current && editID === null) clearPostDraft(current.account.uid);
    setType("text");
    setTitle("");
    setCover("");
    setDescription("");
    setTags("");
    setBody("");
    setPublishAt("");
    setError("");
    setDraftRestored(false);
    setResult(null);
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
        tags: tags
          .split(/[,，]/)
          .map((item) => item.trim())
          .filter(Boolean),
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
      if (!editID) clearPostDraft(current!.account.uid);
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
        <FormSkeleton label="正在读取稿件" />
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
        <LoadError
          title="没能读取稿件"
          message={loadError}
          onRetry={invalidEditID ? undefined : () => setLoadTick((v) => v + 1)}
        >
          <Link to={invalidEditID ? "/publish/post" : `/v/${editID}`} className="btn btn-quiet">
            <ArrowLeft size={14} strokeWidth={1.7} />
            {invalidEditID ? "去写一篇" : "返回详情"}
          </Link>
        </LoadError>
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
            {editID
              ? "保存后详情会按新正文重新渲染。"
              : "正文用 Markdown 写，内容会自动保存在本机，发布后清除。"}
          </p>
        </div>
        <div className="head-meta">
          <Link to="/publish" className="btn btn-quiet">
            <ArrowLeft size={14} strokeWidth={1.7} />
            发视频
          </Link>
        </div>
      </div>

      {editID === null && draftRestored && !result && (
        <div className="publish-draft-note" role="status">
          <span>已恢复上次未发布的草稿，继续写会自动保存在本机。</span>
          <button type="button" className="btn btn-quiet" onClick={discardDraft}>
            丢弃草稿
          </button>
        </div>
      )}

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
                <label htmlFor="post-tags">标签</label>
                <input
                  id="post-tags"
                  className="input"
                  value={tags}
                  onChange={(e) => setTags(e.target.value)}
                  placeholder="用逗号分隔，最多 10 个"
                  maxLength={240}
                />
              </div>
              <div className="field">
                <div className="auth-label-row">
                  <label htmlFor="post-body">正文</label>
                  <div
                    className="rank-switch post-editor-tabs"
                    role="tablist"
                    aria-label="正文视图"
                    onKeyDown={handleTabListKeys}
                  >
                    <button
                      type="button"
                      role="tab"
                      aria-selected={editorTab === "edit"}
                      data-active={editorTab === "edit"}
                      onClick={() => {
                        setEditorTab("edit");
                        setPreviewLoading(false);
                      }}
                    >
                      编辑
                    </button>
                    <button
                      type="button"
                      role="tab"
                      aria-selected={editorTab === "preview"}
                      data-active={editorTab === "preview"}
                      onClick={() => setEditorTab("preview")}
                    >
                      预览
                    </button>
                  </div>
                </div>
                <textarea
                  id="post-body"
                  className="textarea textarea-mono"
                  value={body}
                  onChange={(e) => setBody(e.target.value)}
                  placeholder={"## 小标题\n\n正文段落。\n\n- 列表项\n- 列表项\n\n> 引用\n\n```\n代码块\n```"}
                  rows={16}
                  hidden={editorTab === "preview"}
                />
                {editorTab === "preview" && (
                  <div className="post-preview" aria-busy={previewLoading}>
                    {previewLoading && <span className="hint post-preview-status">正在更新预览…</span>}
                    {previewError ? (
                      <ErrorLine>{previewError}</ErrorLine>
                    ) : previewHTML ? (
                      <div className="prose" dangerouslySetInnerHTML={{ __html: previewHTML }} />
                    ) : !previewLoading ? (
                      <p className="hint">正文还是空的，切回编辑写点内容。</p>
                    ) : null}
                  </div>
                )}
                <span className="hint">支持 Markdown 和外部图片，切到预览查看排版。</span>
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
