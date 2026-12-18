import { useState, type FormEvent } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { ArrowRight, CheckCircle2, Eye, EyeOff } from "lucide-react";
import { ApiError, request } from "../lib/api";
import { AuthFrame } from "../components/AuthFrame";
import { ErrorLine } from "../components/ui";
import { useDocumentTitle } from "../lib/title";

export default function ResetPassword() {
  const [params] = useSearchParams();
  const token = params.get("token") ?? "";
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [show, setShow] = useState(false);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState("");
  useDocumentTitle("重置密码");

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (password !== confirm) {
      setError("两次输入的密码不一样");
      return;
    }
    setBusy(true);
    try {
      await request("/api/auth/reset-password", {
        method: "POST",
        body: { token, password },
      });
      setDone(true);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "重置失败，请重新申请链接");
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthFrame>
      <div className="auth-form">
        <span className="kicker">重置密码</span>
        <h1>{done ? "密码已重置" : "设一个新密码"}</h1>
        {!token ? (
          <div className="auth-notice">
            <span>链接里缺少重置令牌，请重新申请一封邮件。</span>
          </div>
        ) : done ? (
          <div className="auth-notice auth-notice-done">
            <CheckCircle2 size={18} strokeWidth={1.7} />
            <span>旧登录已失效，现在可以用新密码登录。</span>
          </div>
        ) : (
          <p className="lede">至少 8 个字符。重置后其他设备需要重新登录。</p>
        )}
        {token && !done && (
          <form onSubmit={submit}>
            <div className="form-stack">
              <div className="field">
                <label htmlFor="reset-pass">新密码</label>
                <div className="input-affix">
                  <input
                    id="reset-pass"
                    className="input"
                    type={show ? "text" : "password"}
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    autoComplete="new-password"
                    placeholder="至少 8 个字符"
                    autoFocus
                  />
                  <button type="button" onClick={() => setShow((v) => !v)} aria-label="显示密码">
                    {show ? <EyeOff size={16} strokeWidth={1.6} /> : <Eye size={16} strokeWidth={1.6} />}
                  </button>
                </div>
              </div>
              <div className="field">
                <label htmlFor="reset-confirm">再输一次</label>
                <input
                  id="reset-confirm"
                  className="input"
                  type={show ? "text" : "password"}
                  value={confirm}
                  onChange={(e) => setConfirm(e.target.value)}
                  autoComplete="new-password"
                />
              </div>
              <ErrorLine>{error}</ErrorLine>
              <button className="btn btn-primary btn-block" disabled={busy}>
                {busy ? "正在重置" : "重置密码"}
                {!busy && <ArrowRight size={15} strokeWidth={1.8} />}
              </button>
            </div>
          </form>
        )}
      </div>
      <p className="auth-switch">
        {done ? (
          <Link to="/login">去登录</Link>
        ) : !token ? (
          <Link to="/forgot-password">重新申请链接</Link>
        ) : (
          <Link to="/login">回登录</Link>
        )}
      </p>
    </AuthFrame>
  );
}
