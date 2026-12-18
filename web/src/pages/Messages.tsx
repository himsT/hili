import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { Link, useParams } from "react-router-dom";
import { MessageCircle, Send } from "lucide-react";
import {
  ApiError,
  request,
  type ConversationSummary,
  type DirectMessage,
  type MessageThread,
} from "../lib/api";
import { useSession } from "../lib/session";
import { AvatarImage, ErrorLine } from "../components/ui";

export default function Messages() {
  const { current, profileId } = useSession();
  const { uid } = useParams();
  const activeUID = uid ? Number(uid) : 0;
  const [conversations, setConversations] = useState<ConversationSummary[]>([]);
  const [unread, setUnread] = useState(0);
  const [listError, setListError] = useState("");
  const [thread, setThread] = useState<MessageThread | null>(null);
  const [threadError, setThreadError] = useState("");
  const [loadingThread, setLoadingThread] = useState(false);
  const [content, setContent] = useState("");
  const [sending, setSending] = useState(false);
  const bottomRef = useRef<HTMLDivElement | null>(null);

  const loadConversations = useCallback(async () => {
    if (!current) return;
    try {
      const data = await request<{ items: ConversationSummary[]; unread: number }>("/api/messages", {
        token: current.token,
        profileId,
      });
      setConversations(data.items ?? []);
      setUnread(data.unread ?? 0);
      setListError("");
    } catch (err) {
      setListError(err instanceof ApiError ? err.message : "读取私信失败");
    }
  }, [current, profileId]);

  useEffect(() => {
    loadConversations();
  }, [loadConversations]);

  useEffect(() => {
    if (!current || !activeUID) {
      setThread(null);
      return;
    }
    let alive = true;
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
  }, [activeUID, current, profileId, loadConversations]);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ block: "end" });
  }, [thread?.messages.length, activeUID]);

  if (!current) return null;

  async function send(e: FormEvent) {
    e.preventDefault();
    if (!content.trim() || !activeUID) return;
    setSending(true);
    setThreadError("");
    try {
      const data = await request<{ message: DirectMessage }>(`/api/messages/${activeUID}`, {
        method: "POST",
        token: current!.token,
        profileId,
        body: { content: content.trim() },
      });
      setThread((prev) =>
        prev ? { ...prev, messages: [...prev.messages, data.message] } : prev,
      );
      setContent("");
      await loadConversations();
    } catch (err) {
      setThreadError(err instanceof ApiError ? err.message : "发送失败");
    } finally {
      setSending(false);
    }
  }

  return (
    <div>
      <div className="page-head">
        <div>
          <span className="kicker">消息</span>
          <h1>私信</h1>
          <p className="sub">{unread > 0 ? `${unread} 条未读` : "和朋友单独聊"}</p>
        </div>
      </div>

      <div className="messages-layout">
        <aside className="conversation-list">
          {listError && <ErrorLine>{listError}</ErrorLine>}
          {conversations.length === 0 && !listError && (
            <p className="hint">还没有对话。去别人的空间点“私信”开始。</p>
          )}
          {conversations.map((item) => (
            <Link
              key={item.uid}
              to={`/messages/${item.uid}`}
              className="conversation-item"
              data-active={item.uid === activeUID}
            >
              <AvatarImage
                className="follow-avatar"
                fallbackClassName="follow-avatar follow-avatar-fallback"
                name={item.username}
                src={item.avatar_url}
              />
              <span className="conversation-copy">
                <strong>{item.username}</strong>
                <span>{item.last_message || "还没有消息"}</span>
              </span>
              {item.unread > 0 && <span className="conversation-unread">{item.unread}</span>}
            </Link>
          ))}
        </aside>

        <section className="message-thread">
          {!activeUID ? (
            <div className="empty-block">
              <MessageCircle size={24} strokeWidth={1.5} />
              <h2>选一个对话</h2>
              <p>左侧是已有私信，也可以从别人的空间发起。</p>
            </div>
          ) : loadingThread && !thread ? (
            <p className="hint">正在读取</p>
          ) : threadError && !thread ? (
            <div className="empty-block">
              <h2>没能打开对话</h2>
              <p>{threadError}</p>
            </div>
          ) : thread ? (
            <>
              <div className="thread-head">
                <Link to={`/u/${thread.user.uid}`}>{thread.user.username}</Link>
                <span className="hint">UID {thread.user.uid}</span>
              </div>
              <div className="message-list">
                {thread.messages.length === 0 && (
                  <p className="hint">还没有消息，说第一句。</p>
                )}
                {thread.messages.map((msg) => (
                  <div className="message-row" key={msg.id} data-mine={msg.mine}>
                    <div className="message-bubble">{msg.body}</div>
                    <span className="message-time">
                      {new Date(msg.created_at).toLocaleString("zh-CN", {
                        month: "numeric",
                        day: "numeric",
                        hour: "2-digit",
                        minute: "2-digit",
                      })}
                    </span>
                  </div>
                ))}
                <div ref={bottomRef} />
              </div>
              <form className="message-form" onSubmit={send}>
                <textarea
                  className="textarea"
                  value={content}
                  onChange={(e) => setContent(e.target.value)}
                  placeholder="写点什么，最多 2000 字"
                  maxLength={2000}
                  rows={3}
                />
                <ErrorLine>{threadError}</ErrorLine>
                <div className="message-form-foot">
                  <span className="hint">{content.length} / 2000</span>
                  <button className="btn btn-primary" disabled={sending || !content.trim()}>
                    <Send size={14} strokeWidth={1.8} />
                    {sending ? "发送中" : "发送"}
                  </button>
                </div>
              </form>
            </>
          ) : null}
        </section>
      </div>
    </div>
  );
}
