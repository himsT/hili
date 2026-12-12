import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { useSession } from "../lib/session";

const sources = [
  ["01", "哔哩哔哩", "DASH 分轨"],
  ["02", "YouTube", "progressive"],
  ["03", "Vimeo", "direct"],
  ["04", "yt-dlp 支持的站点", "同一适配器"],
];

export function AuthFrame({
  statement,
  asideNote,
  children,
}: {
  statement: ReactNode;
  asideNote: string;
  children: ReactNode;
}) {
  const { site } = useSession();
  const name = site?.site_name ?? "";

  return (
    <div className="auth">
      <aside className="auth-aside">
        <div>
          <Link to="/" className="kicker">
            {name}
          </Link>
          <p className="auth-statement" style={{ marginTop: 40 }}>
            {statement}
          </p>
        </div>
        <div>
          <p className="kicker" style={{ marginBottom: 12 }}>
            源平台
          </p>
          <div className="source-list">
            {sources.map(([idx, label, note]) => (
              <div className="source-row" key={idx}>
                <span>{label}</span>
                <span className="idx">{note}</span>
              </div>
            ))}
          </div>
          <p className="hint" style={{ marginTop: 18, maxWidth: "44ch" }}>
            {asideNote}
          </p>
        </div>
      </aside>
      <section className="auth-panel">{children}</section>
    </div>
  );
}
