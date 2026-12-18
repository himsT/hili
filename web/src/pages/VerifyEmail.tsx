import { useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { CheckCircle2, LoaderCircle } from "lucide-react";
import { ApiError, request } from "../lib/api";
import { useSession } from "../lib/session";
import { AuthFrame } from "../components/AuthFrame";
import { ErrorLine } from "../components/ui";
import { useDocumentTitle } from "../lib/title";

export default function VerifyEmail() {
  const [params] = useSearchParams();
  const token = params.get("token") ?? "";
  const { current, refresh } = useSession();
  const [state, setState] = useState<"working" | "done" | "error">("working");
  const [error, setError] = useState("");
  const started = useRef(false);
  useDocumentTitle("邮箱验证");

  useEffect(() => {
    if (started.current) return;
    started.current = true;
    if (!token) {
      setState("error");
      setError("链接里缺少验证令牌");
      return;
    }
    request("/api/auth/verify-email", {
      method: "POST",
      body: { token },
    })
      .then(async () => {
        setState("done");
        if (current) {
          try {
            await refresh();
          } catch {
            // the banner refreshes on the next page load
          }
        }
      })
      .catch((err) => {
        setState("error");
        setError(err instanceof ApiError ? err.message : "验证失败，请重新发送验证邮件");
      });
    // Run once for the token in the URL.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token]);

  return (
    <AuthFrame>
      <div className="auth-form">
        <span className="kicker">邮箱验证</span>
        <h1>
          {state === "working" ? "正在验证" : state === "done" ? "邮箱已验证" : "验证没有通过"}
        </h1>
        {state === "done" ? (
          <div className="auth-notice auth-notice-done">
            <CheckCircle2 size={18} strokeWidth={1.7} />
            <span>邮箱已验证，现在可以正常发布和互动。</span>
          </div>
        ) : state === "error" ? (
          <>
            <ErrorLine>{error}</ErrorLine>
            <p className="hint">可以到设置的账号页重新发送验证邮件。</p>
          </>
        ) : (
          <div className="auth-notice">
            <LoaderCircle className="spin" size={17} strokeWidth={1.7} />
            <span>正在确认令牌。</span>
          </div>
        )}
      </div>
      <p className="auth-switch">
        {current ? <Link to="/settings">去设置</Link> : <Link to="/login">去登录</Link>}
        {" · "}
        <Link to="/">回首页</Link>
      </p>
    </AuthFrame>
  );
}
