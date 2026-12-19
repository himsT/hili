import {
  Fragment,
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
  type KeyboardEvent,
} from "react";
import { Link, useParams } from "react-router-dom";
import {
  AlertCircle,
  ArrowLeft,
  ArrowUpRight,
  LoaderCircle,
  MessageCircle,
  RefreshCw,
  Search,
  Send,
  X,
} from "lucide-react";
import {
  ApiError,
  request,
  type ConversationSummary,
  type DirectMessage,
  type Emoji,
  type MessageThread,
} from "../lib/api";
import { useSession } from "../lib/session";
import { AvatarImage, ErrorLine, useToast } from "../components/ui";
import { CommentText } from "../components/CommentText";
import { EmojiPicker } from "../components/EmojiPicker";
import { ListRowsSkeleton } from "../components/Feedback";
import { useDocumentTitle } from "../lib/title";
import { refreshUnreadBadges } from "../lib/unread";

function pad(value: number) {
  return String(value).padStart(2, "0");
}

function formatListTime(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const now = new Date();
  const sameDay =
    date.getFullYear() === now.getFullYear() &&
    date.getMonth() === now.getMonth() &&
    date.getDate() === now.getDate();
  if (sameDay) return `${pad(date.getHours())}:${pad(date.getMinutes())}`;
  if (date.getFullYear() === now.getFullYear()) {
    return `${date.getMonth() + 1}/${date.getDate()}`;
  }
  return `${date.getFullYear()}/${date.getMonth() + 1}/${date.getDate()}`;
}

function dayKey(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return `${date.getFullYear()}-${date.getMonth()}-${date.getDate()}`;
}

function dayLabel(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const now = new Date();
  const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const startOfDay = new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
  const diff = Math.round((startOfToday - startOfDay) / 86400000);
  if (diff === 0) return "今天";
  if (diff === 1) return "昨天";
  if (date.getFullYear() === now.getFullYear()) {
    return `${date.getMonth() + 1} 月 ${date.getDate()} 日`;
  }
  return `${date.getFullYear()} 年 ${date.getMonth() + 1} 月 ${date.getDate()} 日`;
}

function formatClock(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return `${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

export default function Messages() {
  const { current, profileId } = useSession();
  const toast = useToast();
  const { uid } = useParams();
  const activeUID = uid ? Number(uid) : 0;
  const [conversations, setConversations] = useState<ConversationSummary[]>([]);
  const [unread, setUnread] = useState(0);
  const [listError, setListError] = useState("");
  const [listLoading, setListLoading] = useState(true);
  const [listReload, setListReload] = useState(0);
  const [query, setQuery] = useState("");
  const [thread, setThread] = useState<MessageThread | null>(null);
  const [threadError, setThreadError] = useState("");
  const [loadingThread, setLoadingThread] = useState(false);
  const [reloadToken, setReloadToken] = useState(0);
  const [content, setContent] = useState("");
  const [emojis, setEmojis] = useState<Emoji[]>([]);
  const [addingEmojiId, setAddingEmojiId] = useState<number | null>(null);
  const [sendingKeys, setSendingKeys] = useState<string[]>([]);
  const sendingRef = useRef(new Set<string>());
  const listRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLTextAreaElement | null>(null);
  const formRef = useRef<HTMLFormElement | null>(null);
  const activeUIDRef = useRef(activeUID);
  activeUIDRef.current = activeUID;
  const accountUIDRef = useRef<number>(current?.account.uid ?? 0);
  accountUIDRef.current = current?.account.uid ?? 0;
  const profileRef = useRef(profileId);
  profileRef.current = profileId;
  const conversationsRequest = useRef(0);
  const viewKey = `${current?.account.uid ?? 0}:${profileId}`;
  useDocumentTitle(thread ? `与 ${thread.user.username} 的私信` : "私信");

  const loadConversations = useCallback(async () => {
    if (!current) return;
    const requestID = ++conversationsRequest.current;
    setListLoading(true);
    try {
      const data = await request<{ items: ConversationSummary[]; unread: number }>("/api/messages", {
        token: current.token,
        profileId,
      });
      if (requestID !== conversationsRequest.current) return;
      setConversations(data.items ?? []);
      setUnread(data.unread ?? 0);
      setListError("");
      refreshUnreadBadges();
    } catch (err) {
      if (requestID !== conversationsRequest.current) return;
      setListError(err instanceof ApiError ? err.message : "读取私信失败");
    } finally {
      if (requestID === conversationsRequest.current) setListLoading(false);
    }
  }, [current, profileId]);

  useEffect(() => {
    setConversations([]);
    setUnread(0);
    setListError("");
    setListLoading(true);
    setQuery("");
  }, [viewKey]);

  useEffect(() => {
    loadConversations();
  }, [loadConversations, listReload]);

  useEffect(() => {
    setAddingEmojiId(null);
  }, [current?.account.uid, profileId]);

  useEffect(() => {
    if (!current) return;
    let alive = true;
    request<{ items: Emoji[] }>("/api/emojis", { token: current.token, profileId })
      .then((data) => {
        if (alive) setEmojis(data.items ?? []);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [current, profileId]);

  useEffect(() => {
    if (!current || !activeUID) {
      setThread(null);
      setThreadError("");
      setLoadingThread(false);
      return;
    }
    let alive = true;
    setThread(null);
    setLoadingThread(true);
    setThreadError("");
    request<MessageThread>(`/api/messages/${activeUID}`, {
      token: current.token,
      profileId,
    })
      .then((data) => {
        if (!alive) return;
        setThread(data);
        setContent("");
        loadConversations();
      })
      .catch((err) => {
        if (alive) setThreadError(err instanceof ApiError ? err.message : "读取对话失败");
      })
      .finally(() => {
        if (alive) setLoadingThread(false);
      });
    return () => {
      alive = false;
    };
  }, [activeUID, current, profileId, loadConversations, reloadToken]);

  useEffect(() => {
    if (!listRef.current) return;
    listRef.current.scrollTop = listRef.current.scrollHeight;
  }, [thread?.messages.length, activeUID]);

  useEffect(() => {
    const el = inputRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 132)}px`;
  }, [content]);

  if (!current) return null;
  const sendingKey = `${current.account.uid}:${profileId}:${activeUID}`;
  const sending = sendingKeys.includes(sendingKey);

  const filtered = query.trim()
    ? conversations.filter((item) => {
        const needle = query.trim().toLowerCase();
        return (
          item.username.toLowerCase().includes(needle) ||
          (item.last_message || "").toLowerCase().includes(needle)
        );
      })
    : conversations;

  async function submitMessage(e?: FormEvent) {
    e?.preventDefault();
    if (!content.trim() || !activeUID) return;
    const targetUID = activeUID;
    const targetAccount = current!.account.uid;
    const targetProfile = profileId;
    const key = `${targetAccount}:${targetProfile}:${targetUID}`;
    if (sendingRef.current.has(key)) return;
    sendingRef.current.add(key);
    setSendingKeys((prev) => (prev.includes(key) ? prev : [...prev, key]));
    const sameView = () =>
      accountUIDRef.current === targetAccount && profileRef.current === targetProfile;
    setThreadError("");
    try {
      const data = await request<{ message: DirectMessage }>(`/api/messages/${targetUID}`, {
        method: "POST",
        token: current!.token,
        profileId,
        body: { content: content.trim() },
      });
      if (!sameView()) return;
      setThread((prev) =>
        prev && prev.user.uid === targetUID
          ? { ...prev, messages: [...prev.messages, data.message] }
          : prev,
      );
      if (activeUIDRef.current === targetUID) setContent("");
      await loadConversations();
    } catch (err) {
      if (sameView() && activeUIDRef.current === targetUID) {
        setThreadError(err instanceof ApiError ? err.message : "发送失败");
      }
    } finally {
      sendingRef.current.delete(key);
      setSendingKeys((prev) => prev.filter((item) => item !== key));
    }
  }

  async function addEmojiToMine(emoji: Emoji) {
    if (!current || emoji.is_mine || addingEmojiId === emoji.id) return;
    const targetAccount = current.account.uid;
    const targetProfile = profileId;
    const sameView = () =>
      accountUIDRef.current === targetAccount && profileRef.current === targetProfile;
    setAddingEmojiId(emoji.id);
    try {
      const data = await request<{ emoji: Emoji }>("/api/emojis", {
        method: "POST",
        token: current.token,
        profileId,
        body: { name: emoji.name, url: emoji.url, is_public: false },
      });
      if (!sameView()) return;
      setEmojis((prev) => [data.emoji, ...prev.filter((item) => item.name !== data.emoji.name)]);
      toast.show(`已添加表情 :${emoji.name}:`);
    } catch (err) {
      if (sameView()) toast.showError(err instanceof ApiError ? err.message : "添加表情失败");
    } finally {
      if (sameView()) setAddingEmojiId(null);
    }
  }

  function insertEmoji(name: string) {
    const token = `:${name}: `;
    setContent((prev) => `${prev}${prev && !prev.endsWith(" ") ? " " : ""}${token}`);
    inputRef.current?.focus();
  }

  function onComposerKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      formRef.current?.requestSubmit();
    }
  }

  return (
    <div className="messages-page">
      {toast.node}
      <div className="messages-shell" data-thread={activeUID ? "true" : "false"}>
        <aside className="conversation-pane">
          <header className="conversation-head">
            <div>
              <h1>私信</h1>
              <p>{unread > 0 ? `${unread} 条未读` : "和朋友单独聊"}</p>
            </div>
            {!(listLoading && conversations.length === 0) && (
              <span className="conversation-count">{conversations.length}</span>
            )}
          </header>

          {conversations.length > 0 && (
            <div className="conversation-search">
              <Search size={15} strokeWidth={1.7} />
              <input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="搜索对话"
                aria-label="搜索对话"
              />
              {query && (
                <button type="button" onClick={() => setQuery("")} aria-label="清除搜索">
                  <X size={14} strokeWidth={1.8} />
                </button>
              )}
            </div>
          )}

          <div className="conversation-list" aria-busy={listLoading}>
            {listLoading && conversations.length === 0 && !listError && (
              <ListRowsSkeleton rows={5} className="conversation-skeleton" />
            )}
            {listError && (
              <div className="conversation-error" role="alert">
                <AlertCircle size={15} strokeWidth={1.7} />
                <span>{listError}</span>
                <button
                  type="button"
                  className="btn btn-quiet"
                  disabled={listLoading}
                  onClick={() => setListReload((v) => v + 1)}
                >
                  <RefreshCw size={12} strokeWidth={1.8} className={listLoading ? "spin" : ""} />
                  {listLoading ? "重试中" : "重试"}
                </button>
              </div>
            )}
            {!listLoading && !listError && conversations.length === 0 && (
              <div className="conversation-empty">
                <span className="conversation-empty-icon">
                  <MessageCircle size={20} strokeWidth={1.5} />
                </span>
                <strong>还没有对话</strong>
                <p>去别人的空间点“私信”开始。</p>
              </div>
            )}
            {conversations.length > 0 && filtered.length === 0 && (
              <p className="conversation-none">没有匹配的对话</p>
            )}
            {filtered.map((item) => (
              <Link
                key={item.uid}
                to={`/messages/${item.uid}`}
                className="conversation-item"
                data-active={item.uid === activeUID}
                aria-current={item.uid === activeUID ? "page" : undefined}
              >
                <AvatarImage
                  className="conversation-avatar"
                  fallbackClassName="conversation-avatar conversation-avatar-fallback"
                  name={item.username}
                  src={item.avatar_url}
                />
                <span className="conversation-copy">
                  <span className="conversation-top">
                    <strong>{item.username}</strong>
                    <time>{formatListTime(item.updated_at)}</time>
                  </span>
                  <span className="conversation-bottom">
                    <span className="conversation-preview">{item.last_message || "还没有消息"}</span>
                    {item.unread > 0 && <span className="conversation-unread">{item.unread > 99 ? "99+" : item.unread}</span>}
                  </span>
                </span>
              </Link>
            ))}
          </div>
        </aside>

        <section className="thread-pane">
          {!activeUID ? (
            <div className="thread-state">
              <span className="thread-state-icon">
                <MessageCircle size={25} strokeWidth={1.45} />
              </span>
              <h2>选一个对话</h2>
              <p>左侧是已有私信，也可以从别人的空间发起。</p>
            </div>
          ) : loadingThread && !thread ? (
            <div className="thread-loading" aria-label="正在读取对话">
              <span className="thread-skeleton" />
              <span className="thread-skeleton" data-side="mine" />
              <span className="thread-skeleton" />
            </div>
          ) : threadError && !thread ? (
            <div className="thread-state">
              <span className="thread-state-icon" data-error="true">
                <MessageCircle size={25} strokeWidth={1.45} />
              </span>
              <h2>没能打开对话</h2>
              <p>{threadError}</p>
              <button className="btn" type="button" onClick={() => setReloadToken((v) => v + 1)}>
                重新读取
              </button>
            </div>
          ) : thread ? (
            <>
              <header className="thread-head">
                <Link to="/messages" className="thread-back" aria-label="返回私信列表">
                  <ArrowLeft size={18} strokeWidth={1.8} />
                </Link>
                <Link to={`/u/${thread.user.uid}`} className="thread-person">
                  <AvatarImage
                    className="thread-avatar"
                    fallbackClassName="thread-avatar thread-avatar-fallback"
                    name={thread.user.username}
                    src={thread.user.avatar_url}
                  />
                  <span className="thread-person-copy">
                    <strong>{thread.user.username}</strong>
                    <span>UID {thread.user.uid}</span>
                  </span>
                </Link>
                <Link
                  to={`/u/${thread.user.uid}`}
                  className="thread-profile"
                  aria-label="打开个人主页"
                  title="打开个人主页"
                >
                  <ArrowUpRight size={16} strokeWidth={1.8} />
                </Link>
              </header>

              <div className="message-list" ref={listRef}>
                {thread.messages.length === 0 && (
                  <div className="thread-state thread-state-inline">
                    <span className="thread-state-icon">
                      <MessageCircle size={22} strokeWidth={1.5} />
                    </span>
                    <h2>还没有消息</h2>
                    <p>跟 {thread.user.username} 打个招呼吧。</p>
                  </div>
                )}
                {thread.messages.map((msg, index) => {
                  const previous = index > 0 ? thread.messages[index - 1] : null;
                  const newDay = !previous || dayKey(previous.created_at) !== dayKey(msg.created_at);
                  return (
                    <Fragment key={msg.id}>
                      {newDay && (
                        <div className="message-day">
                          <span>{dayLabel(msg.created_at)}</span>
                        </div>
                      )}
                      <div className="message-row" data-mine={msg.mine}>
                        <div className="message-bubble">
                          <CommentText
                            content={msg.body}
                            emojis={emojis}
                            onAddEmoji={addEmojiToMine}
                            addingEmojiId={addingEmojiId}
                          />
                        </div>
                        <span className="message-time">{formatClock(msg.created_at)}</span>
                      </div>
                    </Fragment>
                  );
                })}
              </div>

              <form className="message-form" ref={formRef} onSubmit={submitMessage}>
                <div className="composer-box">
                  <EmojiPicker emojis={emojis} onPick={insertEmoji} />
                  <textarea
                    ref={inputRef}
                    className="composer-input"
                    value={content}
                    onChange={(e) => setContent(e.target.value)}
                    onKeyDown={onComposerKeyDown}
                    placeholder={`发消息给 ${thread.user.username}`}
                    maxLength={2000}
                    rows={1}
                    aria-label="消息内容"
                  />
                  <button
                    className="composer-send"
                    type="submit"
                    disabled={sending || !content.trim()}
                    aria-label={sending ? "发送中" : "发送"}
                    title="发送"
                  >
                    {sending ? (
                      <LoaderCircle className="spin" size={17} strokeWidth={1.9} />
                    ) : (
                      <Send size={16} strokeWidth={1.9} />
                    )}
                  </button>
                </div>
                <ErrorLine>{threadError}</ErrorLine>
                <div className="composer-foot">
                  <span className="composer-tip">Enter 发送，Shift + Enter 换行</span>
                  <span>{content.length} / 2000</span>
                </div>
              </form>
            </>
          ) : null}
        </section>
      </div>
    </div>
  );
}
