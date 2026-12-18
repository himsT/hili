import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { Play } from "lucide-react";
import { useSession } from "../lib/session";

export function AuthFrame({ children }: { children: ReactNode }) {
  const { site } = useSession();

  return (
    <div className="auth-minimal">
      <div className="auth-minimal-backdrop" aria-hidden="true" />
      <main className="auth-minimal-card">
        <Link to="/" className="auth-minimal-brand">
          <span className="auth-brand-mark" aria-hidden="true">
            <Play size={11} strokeWidth={2.2} fill="currentColor" />
          </span>
          {site?.site_name ?? ""}
        </Link>
        {children}
        <p className="auth-about">
          <Link to="/about">关于本站与开源声明</Link>
        </p>
      </main>
    </div>
  );
}
