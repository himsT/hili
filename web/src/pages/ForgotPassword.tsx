import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { ArrowRight, MailCheck } from "lucide-react";
import { ApiError, request } from "../lib/api";
import { AuthFrame } from "../components/AuthFrame";
import { ErrorLine } from "../components/ui";
import { useDocumentTitle } from "../lib/title";

export default function ForgotPassword() {
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  const [error, setError] = useState("");
  useDocumentTitle("找回密码");

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!email.trim()) {
      setError("先填注册时用的邮箱");
      return;
    }
    setBusy(true);
    try {
      await request("/api/auth/forgot-password", {
        method: "POST",
        body: { email: email.trim() },
      });
      setSent(true);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "发送失败，请稍后再试");
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthFrame>
      <form className="auth-form" onSubmit={submit}>
        <span className="kicker">找回密码</span>
        <h1>重置密码</h1>
        <p className="lede">
          填写注册时用的邮箱，会收到一封重置链接。链接 30 分钟内有效，只能用一次。
        </p>
        {sent ? (
          <div className="auth-notice auth-notice-done">
            <MailCheck size={18} strokeWidth={1.7} />
            <span>如果这个邮箱已经注册，重置链接已经发出，请检查收件箱和垃圾邮件。</span>
          </div>
        ) : (
          <div className="form-stack">
            <div className="field">
              <label htmlFor="forgot-email">邮箱</label>
              <input
                id="forgot-email"
                className="input"
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                autoComplete="email"
                placeholder="you@example.com"
                autoFocus
              />
            </div>
            <ErrorLine>{error}</ErrorLine>
            <button className="btn btn-primary btn-block" disabled={busy}>
              {busy ? "正在发送" : "发送重置链接"}
              {!busy && <ArrowRight size={15} strokeWidth={1.8} />}
            </button>
          </div>
        )}
      </form>
      <p className="auth-switch">
        想起来了？
        <Link to="/login">回登录</Link>
      </p>
    </AuthFrame>
  );
}
