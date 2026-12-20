import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ArrowLeft, ArrowRight, Image as ImageIcon, LoaderCircle, RotateCcw } from "lucide-react";
import { ApiError, request } from "../lib/api";
import { useSession } from "../lib/session";
import { ErrorLine } from "../components/ui";
import { FormSkeleton, LoadError } from "../components/Feedback";
import { useDocumentTitle } from "../lib/title";

type VideoDraft = {
  id: number;
  title: string;
  cover_url: string;
  description: string;
  author_name: string;
  tags: string[];
  source_platform: string;
  source_title: string;
  source_cover_url: string;
  source_description: string;
  source_author_name: string;
};

type Fields = {
  title: string;
  cover: string;
  description: string;
  author: string;
  tags: string;
};

function fieldsFrom(draft: VideoDraft): Fields {
  return {
    title: draft.title,
    cover: draft.cover_url,
    description: draft.description,
    author: draft.author_name,
    tags: (draft.tags ?? []).join(","),
  };
}

function sameFields(a: Fields, b: Fields) {
  return (
    a.title === b.title &&
    a.cover === b.cover &&
    a.description === b.description &&
    a.author === b.author &&
    a.tags === b.tags
  );
}

export default function EditVideo() {
  const { current, profileId } = useSession();
  const navigate = useNavigate();
  const { id } = useParams();
  const parsedID = id ? Number(id) : null;
  const videoID = parsedID !== null && Number.isInteger(parsedID) && parsedID > 0 ? parsedID : null;
  const invalidID = id !== undefined && videoID === null;
  const [draft, setDraft] = useState<VideoDraft | null>(null);
  const [initial, setInitial] = useState<Fields | null>(null);
  const [title, setTitle] = useState("");
  const [cover, setCover] = useState("");
  const [description, setDescription] = useState("");
  const [author, setAuthor] = useState("");
  const [tags, setTags] = useState("");
  const [loading, setLoading] = useState(videoID !== null || invalidID);
  const [loadError, setLoadError] = useState("");
  const [loadTick, setLoadTick] = useState(0);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  const [coverFailed, setCoverFailed] = useState(false);
  const submitBusy = useRef(false);
  useDocumentTitle(draft ? `编辑视频：${draft.title}` : "编辑视频信息");

  const fields: Fields = { title, cover, description, author, tags };
  const dirty = initial !== null && !sameFields(fields, initial);

  useEffect(() => {
    setCoverFailed(false);
  }, [cover]);

  useEffect(() => {
    if (!dirty) return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [dirty]);

  useEffect(() => {
    if (invalidID) {
      setLoading(false);
      setLoadError("稿件 ID 无效");
      return;
    }
    if (!videoID || !current) return;
    let alive = true;
    setLoading(true);
    setLoadError("");
    request<{ video: VideoDraft }>(`/api/videos/${videoID}/manage`, {
      token: current.token,
      profileId,
    })
      .then((data) => {
        if (!alive) return;
        const next = data.video;
        setDraft(next);
        const loaded = fieldsFrom(next);
        setInitial(loaded);
        setTitle(loaded.title);
        setCover(loaded.cover);
        setDescription(loaded.description);
        setAuthor(loaded.author);
        setTags(loaded.tags);
        setLoadError("");
        setError("");
        setSaved(false);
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
  }, [videoID, invalidID, current, profileId, loadTick]);

  if (!current) return null;

  function updateFields(patch: Partial<Fields>) {
    if (patch.title !== undefined) setTitle(patch.title);
    if (patch.cover !== undefined) setCover(patch.cover);
    if (patch.description !== undefined) setDescription(patch.description);
    if (patch.author !== undefined) setAuthor(patch.author);
    if (patch.tags !== undefined) setTags(patch.tags);
    setSaved(false);
    setError("");
  }

  function restoreSource() {
    if (!draft) return;
    updateFields({
      title: draft.source_title || draft.title,
      cover: draft.source_cover_url,
      description: draft.source_description,
      author: draft.source_author_name,
    });
  }

  function resetChanges() {
    if (!initial) return;
    updateFields(initial);
  }

  function onFormKeyDown(e: KeyboardEvent<HTMLFormElement>) {
    if (e.repeat || e.nativeEvent.isComposing) return;
    if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
      e.preventDefault();
      e.currentTarget.requestSubmit();
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!videoID || !current || submitBusy.current) return;
    if (!title.trim()) {
      setError("标题还没写");
      return;
    }
    if (cover.trim() && !/^https?:\/\//i.test(cover.trim())) {
      setError("封面需为 http 或 https 链接");
      return;
    }
    submitBusy.current = true;
    setBusy(true);
    setError("");
    setSaved(false);
    try {
      const data = await request<{ video: VideoDraft }>(`/api/videos/${videoID}/manage`, {
        method: "PATCH",
        token: current.token,
        profileId,
        body: {
          title: title.trim(),
          cover_url: cover.trim(),
          description: description.trim(),
          author_name: author.trim(),
          tags: tags
            .split(/[,，]/)
            .map((item) => item.trim())
            .filter(Boolean),
        },
      });
      const next = data.video;
      setDraft(next);
      const loaded = fieldsFrom(next);
      setInitial(loaded);
      setTitle(loaded.title);
      setCover(loaded.cover);
      setDescription(loaded.description);
      setAuthor(loaded.author);
      setTags(loaded.tags);
      setSaved(true);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请稍后再试");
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
            <h1>编辑视频信息</h1>
          </div>
        </div>
        <FormSkeleton label="正在读取稿件" />
      </div>
    );
  }

  if (loadError || !draft) {
    return (
      <div>
        <div className="page-head">
          <div>
            <span className="kicker">投稿</span>
            <h1>编辑视频信息</h1>
          </div>
        </div>
        <LoadError
          title="没能读取稿件"
          message={loadError || "稿件不存在"}
          onRetry={invalidID ? undefined : () => setLoadTick((v) => v + 1)}
        >
          <Link to={videoID ? `/v/${videoID}` : "/publish"} className="btn btn-quiet">
            <ArrowLeft size={14} strokeWidth={1.7} />
            {videoID ? "返回详情" : "去发布视频"}
          </Link>
        </LoadError>
      </div>
    );
  }

  const sourceChanged =
    (draft.source_title && title !== draft.source_title) ||
    cover !== draft.source_cover_url ||
    description !== draft.source_description ||
    author !== draft.source_author_name;
  const trimmedCover = cover.trim();

  return (
    <div>
      <div className="page-head">
        <div>
          <span className="kicker">投稿</span>
          <h1>编辑视频信息</h1>
          <p className="sub">修改本站展示的标题、封面、作者和简介，源平台信息保持不变。</p>
        </div>
        <div className="head-meta">
          <Link to={`/v/${draft.id}`} className="btn btn-quiet">
            <ArrowLeft size={14} strokeWidth={1.7} />
            返回详情
          </Link>
        </div>
      </div>

      <div className="publish-grid single">
        <form className="publish-form" onSubmit={submit} onKeyDown={onFormKeyDown}>
          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">源平台信息</span>
              <button
                type="button"
                className="btn btn-quiet"
                disabled={!sourceChanged || busy}
                onClick={restoreSource}
                title="把表单内容恢复为源平台解析到的值"
              >
                <RotateCcw size={13} strokeWidth={1.7} />
                恢复源平台信息
              </button>
            </div>
            <div className="video-edit-source-card">
              <div className="video-edit-source-thumb">
                {draft.source_cover_url ? (
                  <img
                    src={draft.source_cover_url}
                    alt=""
                    loading="lazy"
                    decoding="async"
                    referrerPolicy="no-referrer"
                    onError={(e) => {
                      e.currentTarget.style.display = "none";
                    }}
                  />
                ) : (
                  <ImageIcon size={20} strokeWidth={1.4} />
                )}
              </div>
              <div className="video-edit-source-copy">
                <strong>{draft.source_title || "源平台没有标题"}</strong>
                <span>
                  {draft.source_author_name || "未知作者"}
                  {draft.source_platform ? ` · ${draft.source_platform}` : ""}
                </span>
                <p>{draft.source_description || "源平台没有简介。"}</p>
              </div>
            </div>
          </section>

          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">稿件信息</span>
              <span className="hint">清空封面、简介或作者会恢复源平台的值</span>
            </div>
            <div className="publish-fields">
              <div className="field">
                <label htmlFor="edit-title">标题</label>
                <input
                  id="edit-title"
                  className="input input-lead"
                  value={title}
                  onChange={(e) => updateFields({ title: e.target.value })}
                  maxLength={200}
                  autoFocus
                />
              </div>
              <div className="field">
                <label htmlFor="edit-author">作者名</label>
                <input
                  id="edit-author"
                  className="input"
                  value={author}
                  onChange={(e) => updateFields({ author: e.target.value })}
                  maxLength={100}
                  placeholder="留空恢复源平台作者"
                />
              </div>
              <div className="field">
                <label htmlFor="edit-tags">标签</label>
                <input
                  id="edit-tags"
                  className="input"
                  value={tags}
                  onChange={(e) => updateFields({ tags: e.target.value })}
                  maxLength={240}
                  placeholder="用逗号分隔，最多 10 个"
                />
              </div>
              <div className="field">
                <div className="auth-label-row">
                  <label htmlFor="edit-desc">简介</label>
                  <span className="hint">{description.length} / 5000</span>
                </div>
                <textarea
                  id="edit-desc"
                  className="textarea"
                  value={description}
                  onChange={(e) => updateFields({ description: e.target.value })}
                  placeholder="留空恢复源平台简介"
                  maxLength={5000}
                  rows={4}
                />
              </div>
            </div>
          </section>

          <section className="publish-block">
            <div className="publish-block-head">
              <span className="kicker">封面</span>
              {cover && (
                <button
                  type="button"
                  className="btn btn-quiet"
                  onClick={() => updateFields({ cover: "" })}
                >
                  清除封面
                </button>
              )}
            </div>
            <div className="video-edit-cover-row">
              <div className="video-edit-cover-preview">
                {trimmedCover && !coverFailed ? (
                  <img
                    key={trimmedCover}
                    src={trimmedCover}
                    alt="封面预览"
                    decoding="async"
                    referrerPolicy="no-referrer"
                    onError={() => setCoverFailed(true)}
                  />
                ) : (
                  <span>
                    <ImageIcon size={20} strokeWidth={1.4} />
                    {trimmedCover ? "封面加载失败" : "未设置封面"}
                  </span>
                )}
              </div>
              <div className="field">
                <label htmlFor="edit-cover">封面地址</label>
                <input
                  id="edit-cover"
                  className="input"
                  value={cover}
                  onChange={(e) => updateFields({ cover: e.target.value })}
                  maxLength={2048}
                  placeholder="https://..."
                />
                <span className="hint">目前使用源平台封面。</span>
              </div>
            </div>
          </section>

          {saved && (
            <div className="publish-result" role="status">
              <span className="kicker">已保存</span>
              <strong>{title.trim()}</strong>
              <span className="hint">详情页、列表和空间会立即显示新信息。</span>
              <div style={{ display: "flex", gap: 8, marginTop: 10, flexWrap: "wrap" }}>
                <button type="button" className="btn btn-primary" onClick={() => navigate(`/v/${draft.id}`)}>
                  打开详情
                  <ArrowRight size={15} strokeWidth={1.8} />
                </button>
                <button type="button" className="btn" onClick={() => setSaved(false)}>
                  继续编辑
                </button>
              </div>
            </div>
          )}

          <ErrorLine>{error}</ErrorLine>

          <div className="publish-actions">
            <div className="video-edit-actions-note">
              <span className="hint edit-video-shortcut">Ctrl / ⌘ + Enter 保存</span>
              <button
                type="button"
                className="btn btn-quiet"
                disabled={!dirty || busy}
                onClick={resetChanges}
              >
                撤销改动
              </button>
            </div>
            <button className="btn btn-primary" disabled={busy || !dirty}>
              {busy && <LoaderCircle className="spin" size={14} strokeWidth={1.8} />}
              {busy ? "正在保存" : "保存修改"}
              {!busy && <ArrowRight size={15} strokeWidth={1.8} />}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
