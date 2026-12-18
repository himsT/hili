import { useState, type FormEvent } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { ArrowRight, Eye, EyeOff } from "lucide-react";
import { ApiError } from "../lib/api";
import { useSession } from "../lib/session";
import { ErrorLine } from "../components/ui";

export default function Login() {
  const { login, site } = useSession();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const adding = params.get("add") === "1";
  const rawNext = params.get("next") ?? "/";
  const next = rawNext.startsWith("/") && !rawNext.startsWith("//") ? rawNext : "/";
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [show, setShow] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      await login(username.trim(), password);
      navigate(next, { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "登录失败，请稍后再试");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="auth-minimal">
      <div className="auth-minimal-card">
        <Link to="/" className="auth-minimal-brand">
          {site?.site_name || "hili"}
        </Link>
        <span className="kicker">{adding ? "追加账号" : "登录"}</span>
        <h1>{adding ? "再挂一个账号" : "登录"}</h1>
        <p className="lede">
          {adding ? "新账号会加进本机账号列表，随时可以切回去。" : "用账号名和密码进入。"}
        </p>
        <form className="auth-form" onSubmit={submit}>
          <div className="form-stack">
            <div className="field">
              <label htmlFor="login-name">账号名</label>
              <input
                id="login-name"
                className="input"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                autoComplete="username"
                autoFocus
              />
            </div>
            <div className="field">
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                <label htmlFor="login-pass">密码</label>
                <Link to="/forgot-password" className="auth-minimal-link">
                  忘记密码
                </Link>
              </div>
              <div className="input-affix">
                <input
                  id="login-pass"
                  className="input"
                  type={show ? "text" : "password"}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  autoComplete="current-password"
                />
                <button type="button" onClick={() => setShow((v) => !v)} aria-label="显示密码">
                  {show ? <EyeOff size={16} strokeWidth={1.6} /> : <Eye size={16} strokeWidth={1.6} />}
                </button>
              </div>
            </div>
            <ErrorLine>{error}</ErrorLine>
            <button className="btn btn-primary btn-block" disabled={busy}>
              {busy ? "正在登录" : "登录"}
              {!busy && <ArrowRight size={15} strokeWidth={1.8} />}
            </button>
          </div>
        </form>
        <p className="auth-switch">
          {site?.registration_open ? (
            <>
              还没有账号？
              <Link to={adding ? "/register?add=1" : "/register"}>注册一个</Link>
            </>
          ) : (
            "本站目前关闭了注册。"
          )}
        </p>
      </div>
    </div>
  );
}
