import { useRef, useState, type FormEvent } from "react";
import { Link, useLocation } from "react-router-dom";
import { Flag } from "lucide-react";
import { ApiError, request } from "../lib/api";
import { useSession } from "../lib/session";
import { ErrorLine, Modal } from "./ui";

export function ReportDialog({
  targetType,
  targetId,
  onClose,
}: {
  targetType: "video" | "comment" | "danmaku" | "user";
  targetId: number;
  onClose: () => void;
}) {
  const { current, profileId } = useSession();
  const location = useLocation();
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);
  const submitBusy = useRef(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!current || !reason.trim() || submitBusy.current) return;
    submitBusy.current = true;
    setBusy(true);
    setError("");
    try {
      await request("/api/reports", {
        method: "POST",
        token: current.token,
        profileId,
        body: { target_type: targetType, target_id: targetId, reason: reason.trim() },
      });
      setDone(true);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "提交失败");
    } finally {
      submitBusy.current = false;
      setBusy(false);
    }
  }

  if (!current) {
    const next = `${location.pathname}${location.search}`;
    return (
      <Modal title="举报" onClose={onClose}>
        <div className="report-done">
          <Flag size={20} strokeWidth={1.6} />
          <p>登录后才能提交举报。</p>
          <div style={{ display: "flex", gap: 8 }}>
            <button type="button" className="btn btn-quiet" onClick={onClose}>
              取消
            </button>
            <Link
              className="btn btn-primary"
              to={`/login?next=${encodeURIComponent(next)}`}
              onClick={onClose}
            >
              去登录
            </Link>
          </div>
        </div>
      </Modal>
    );
  }

  return (
    <Modal title="举报" onClose={onClose}>
      {done ? (
        <div className="report-done">
          <Flag size={20} strokeWidth={1.6} />
          <p>已提交，管理员会处理。</p>
          <button className="btn btn-primary" onClick={onClose}>
            关闭
          </button>
        </div>
      ) : (
        <form className="report-form" onSubmit={submit}>
          <textarea
            className="textarea"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder="写清楚问题，最多 500 字"
            aria-label="举报原因"
            maxLength={500}
            rows={4}
            autoFocus
          />
          <ErrorLine>{error}</ErrorLine>
          <div className="report-actions">
            <span className="hint">{reason.length} / 500</span>
            <div style={{ display: "flex", gap: 8 }}>
              <button type="button" className="btn btn-quiet" onClick={onClose}>
                取消
              </button>
              <button className="btn btn-primary" disabled={busy || !reason.trim()}>
                {busy ? "提交中" : "提交"}
              </button>
            </div>
          </div>
        </form>
      )}
    </Modal>
  );
}
