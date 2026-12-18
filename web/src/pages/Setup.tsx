import { useState, type FormEvent } from "react";
import { Navigate, useNavigate } from "react-router-dom";
import { ArrowLeft, ArrowRight, Check } from "lucide-react";
import { ApiError } from "../lib/api";
import { useSession } from "../lib/session";
import { ErrorLine } from "../components/ui";
import { useDocumentTitle } from "../lib/title";

export default function Setup() {
  useDocumentTitle("建站引导");
  const { completeSetup, site, current } = useSession();
  const navigate = useNavigate();
  const [step, setStep] = useState(0);
  const [siteName, setSiteName] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [email, setEmail] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const preview = siteName.trim();

  if (site && !site.setup_required) {
    return <Navigate to={current ? "/" : "/login"} replace />;
  }

  function next() {
    setError("");
    if (siteName.trim().length === 0) {
      setError("先给站点起个名字");
      return;
    }
    if ([...siteName.trim()].length > 40) {
      setError("站点名最多 40 个字");
      return;
    }
    setStep(1);
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (password !== confirm) {
      setError("两次输入的密码不一样");
      return;
    }
    setBusy(true);
    try {
      await completeSetup({
        site_name: siteName.trim(),
        admin_username: username.trim(),
        admin_password: password,
        admin_email: email.trim(),
      });
      navigate("/", { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "建立站点失败，请稍后再试");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="gate">
      <aside className="gate-brand">
        <div>
          <div className="gate-topline">
            <span className="kicker">建立站点</span>
            <span className="kicker">只此一次</span>
          </div>
          <h1 className="gate-wordmark" aria-live="polite">
            {preview || "未命名"}
          </h1>
          <p className="gate-tagline">
            这个站不存视频，只存链接。把源平台的地址放进来，播放、评论、弹幕都在这里发生。
            源平台的内容保持只读，站内的每一次点赞都记在本地。
          </p>
        </div>
        <div className="gate-notes">
          <div className="gate-note">
            <strong>不储存</strong>
            <p>媒体文件留在源站，本站只保存解析出的地址与封面。</p>
          </div>
          <div className="gate-note">
            <strong>分开记账</strong>
            <p>源站数据与本地互动分开统计，详情页两边都看得到。</p>
          </div>
          <div className="gate-note">
            <strong>你来负责</strong>
            <p>解析层默认开启。部署者需要自行确认抓取行为在当地合规。</p>
          </div>
        </div>
      </aside>

      <section className="gate-panel">
        <div className="gate-form">
          <div className="steps" aria-label="进度">
            <span className="step" data-active={step === 0} data-done={step > 0}>
              <span className="idx">{step > 0 ? <Check size={11} /> : "01"}</span>
              站点名称
            </span>
            <span className="step" data-active={step === 1}>
              <span className="idx">02</span>
              管理员
            </span>
          </div>

          {step === 0 ? (
            <>
              <h1>先把名字定下来</h1>
              <p className="lede">
                它会出现在导航、页面标题和所有对外文案里。之后可以在后台设置中修改。
              </p>
              <div className="form-stack">
                <div className="field">
                  <label htmlFor="site-name">站点名称</label>
                  <input
                    id="site-name"
                    className="input"
                    value={siteName}
                    onChange={(e) => setSiteName(e.target.value)}
                    placeholder="输入 1 到 40 个字"
                    maxLength={40}
                    autoFocus
                  />
                  <span className="hint">左侧的大字会跟着输入变化，那是首页将显示的站点名。</span>
                </div>
                <ErrorLine>{error}</ErrorLine>
                <div className="form-actions">
                  <span className="kicker">01 / 02</span>
                  <button className="btn btn-primary" onClick={next}>
                    下一步
                    <ArrowRight size={15} strokeWidth={1.8} />
                  </button>
                </div>
              </div>
            </>
          ) : (
            <form onSubmit={submit}>
              <h1>设置管理员</h1>
              <p className="lede">
                第一个账号自动成为管理员，UID 为 1。管理员可以查看后台、修改全站配置。
              </p>
              <div className="form-stack">
                <div className="field">
                  <label htmlFor="admin-name">账号名</label>
                  <input
                    id="admin-name"
                    className="input"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    autoComplete="username"
                    placeholder="2 到 24 个字符"
                    autoFocus
                  />
                </div>
                <div className="field">
                  <label htmlFor="admin-pass">密码</label>
                  <input
                    id="admin-pass"
                    className="input"
                    type="password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    autoComplete="new-password"
                    placeholder="至少 8 个字符"
                  />
                </div>
                <div className="field">
                  <label htmlFor="admin-confirm">再输一次密码</label>
                  <input
                    id="admin-confirm"
                    className="input"
                    type="password"
                    value={confirm}
                    onChange={(e) => setConfirm(e.target.value)}
                    autoComplete="new-password"
                  />
                </div>
                <div className="field">
                  <label htmlFor="admin-email">邮箱（可选）</label>
                  <input
                    id="admin-email"
                    className="input"
                    type="email"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    placeholder="只在找回密码时使用"
                  />
                </div>
                <ErrorLine>{error}</ErrorLine>
                <div className="form-actions">
                  <button type="button" className="btn btn-quiet" onClick={() => setStep(0)}>
                    <ArrowLeft size={14} strokeWidth={1.8} />
                    上一步
                  </button>
                  <button className="btn btn-primary" disabled={busy}>
                    {busy ? "正在建立" : "建立站点"}
                    {!busy && <ArrowRight size={15} strokeWidth={1.8} />}
                  </button>
                </div>
              </div>
              <p className="form-foot">
                表格提交后，站点名写入数据库，管理员账号同时创建。数据库连接和端口写在
                config.toml，改完需要重启。
              </p>
            </form>
          )}
        </div>
      </section>
    </div>
  );
}
