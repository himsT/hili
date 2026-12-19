import { useEffect, useState, type FormEvent } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { ArrowRight } from "lucide-react";
import { ApiError } from "../lib/api";
import { useSession } from "../lib/session";
import { AuthFrame } from "../components/AuthFrame";
import { ErrorLine, PasswordInput } from "../components/ui";
import { useDocumentTitle } from "../lib/title";
import { safeNextPath } from "../lib/next";

export default function Login() {
  const { login, site } = useSession();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const adding = params.get("add") === "1";
  const next = safeNextPath(params.get("next"));
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  useDocumentTitle(adding ? "追加账号" : "登录");

  useEffect(() => {
    try {
      const value = sessionStorage.getItem("hili.auth_notice.v1");
      if (value) {
        setNotice(value);
        sessionStorage.removeItem("hili.auth_notice.v1");
      }
    } catch {
      // private mode may block storage
    }
  }, []);

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      await login(username.trim(), password);
      navigate(next, { replace: true });
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.code === "unauthorized"
            ? "账号名或密码不正确"
            : err.message
          : "登录失败，请稍后再试",
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthFrame>
      <form className="auth-form" onSubmit={submit}>
        <span className="kicker">{adding ? "追加账号" : "登录"}</span>
        <h1>{adding ? "再挂一个账号" : "欢迎回来"}</h1>
        <p className="lede">
          {adding ? "新账号会加进本机账号列表，随时可以切回去。" : "用账号名和密码进入。"}
        </p>
        {notice && (
          <p className="hint auth-notice" role="status">
            {notice}
          </p>
        )}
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
            <div className="auth-label-row">
              <label htmlFor="login-pass">密码</label>
              <Link to="/forgot-password" className="auth-minimal-link">
                忘记密码
              </Link>
            </div>
            <PasswordInput
              id="login-pass"
              value={password}
              onChange={setPassword}
              autoComplete="current-password"
            />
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
    </AuthFrame>
  );
}
