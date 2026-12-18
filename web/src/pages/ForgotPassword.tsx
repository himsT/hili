import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { ArrowRight } from "lucide-react";
import { ApiError, request } from "../lib/api";
import { AuthFrame } from "../components/AuthFrame";
import { ErrorLine } from "../components/ui";

export default function ForgotPassword() {
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  const [error, setError] = useState("");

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
    <AuthFrame
      statement={
        <>
          钥匙丢了，
          <br />
          走<em>邮箱</em>找回。
        </>
      }
      asideNote="重置链接 30 分钟内有效，只能使用一次。重置后所有旧登录都会失效。"
    >
      <form className="auth-form" onSubmit={submit}>
        <span className="kicker">找回密码</span>
        <h1 style={{ marginTop: 10 }}>收一封重置邮件</h1>
        <p className="lede">填写绑定邮箱。为了不暴露账号是否存在，无论邮箱是否注册都会返回相同结果。</p>
        {sent ? (
          <div className="key-reveal">
            <span className="warn">如果这个邮箱已经注册，重置链接已经发出，请检查收件箱和垃圾邮件。</span>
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
        <p className="auth-switch">
          想起来了？
          <Link to="/login">回登录</Link>
        </p>
      </form>
    </AuthFrame>
  );
}
