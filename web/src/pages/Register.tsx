import { useState, type FormEvent } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { ArrowRight, Eye, EyeOff } from "lucide-react";
import { ApiError } from "../lib/api";
import { useSession } from "../lib/session";
import { AuthFrame } from "../components/AuthFrame";
import { ErrorLine } from "../components/ui";

export default function Register() {
  const { register, site } = useSession();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const adding = params.get("add") === "1";
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [email, setEmail] = useState("");
  const [show, setShow] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const closed = site?.registration_open === false;

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (password !== confirm) {
      setError("两次输入的密码不一样");
      return;
    }
    if (site?.email_verification_enabled && !email.trim()) {
      setError("本站开启了邮箱验证，先填一个邮箱");
      return;
    }
    setBusy(true);
    try {
      await register(username.trim(), password, email.trim());
      navigate("/", { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "注册失败，请稍后再试");
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthFrame
      statement={
        <>
          先有账号，
          <br />
          再有<em>画像</em>。
        </>
      }
      asideNote="画像决定推荐流的走向。可以为一个账号建多个画像，给不同的人、不同的心情各留一条路。"
    >
      <form className="auth-form" onSubmit={submit}>
        <span className="kicker">{adding ? "追加账号" : "注册"}</span>
        <h1 style={{ marginTop: 10 }}>{adding ? "再建一个账号" : "建一个账号"}</h1>
        <p className="lede">
          UID 按注册顺序分配，之后不能更改。账号名每 7 天可以改一次。
        </p>
        {closed ? (
          <div className="key-reveal">
            <span className="warn">本站目前关闭了注册。管理员可以在后台重新打开。</span>
          </div>
        ) : (
          <div className="form-stack">
            <div className="field">
              <label htmlFor="reg-name">账号名</label>
              <input
                id="reg-name"
                className="input"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                autoComplete="username"
                placeholder="字母、数字、点、下划线或连字符"
                autoFocus
              />
            </div>
            <div className="field">
              <label htmlFor="reg-pass">密码</label>
              <div className="input-affix">
                <input
                  id="reg-pass"
                  className="input"
                  type={show ? "text" : "password"}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  autoComplete="new-password"
                  placeholder="至少 8 个字符"
                />
                <button type="button" onClick={() => setShow((v) => !v)} aria-label="显示密码">
                  {show ? <EyeOff size={16} strokeWidth={1.6} /> : <Eye size={16} strokeWidth={1.6} />}
                </button>
              </div>
            </div>
            <div className="field">
              <label htmlFor="reg-confirm">再输一次密码</label>
              <input
                id="reg-confirm"
                className="input"
                type={show ? "text" : "password"}
                value={confirm}
                onChange={(e) => setConfirm(e.target.value)}
                autoComplete="new-password"
              />
            </div>
            <div className="field">
              <label htmlFor="reg-email">
                {site?.email_verification_enabled ? "邮箱（用于验证）" : "邮箱（可选）"}
              </label>
              <input
                id="reg-email"
                className="input"
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="用于验证和找回密码"
              />
            </div>
            <ErrorLine>{error}</ErrorLine>
            <button className="btn btn-primary btn-block" disabled={busy}>
              {busy ? "正在创建" : "创建账号"}
              {!busy && <ArrowRight size={15} strokeWidth={1.8} />}
            </button>
          </div>
        )}
        <p className="auth-switch">
          已经有账号了？
          <Link to={adding ? "/login?add=1" : "/login"}>去登录</Link>
        </p>
      </form>
    </AuthFrame>
  );
}
