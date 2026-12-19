import type { ReactNode } from "react";
import { AlertCircle, RefreshCw } from "lucide-react";

export function CardGridSkeleton({
  count = 4,
  className = "video-grid",
}: {
  count?: number;
  className?: string;
}) {
  return (
    <div className={className} role="status" aria-label="正在读取">
      {Array.from({ length: count }, (_, i) => (
        <div className="video-card skeleton" key={i} aria-hidden="true">
          <div className="thumb" />
          <div className="sk-title">
            <span />
            <span />
          </div>
          <div className="sk-meta" />
        </div>
      ))}
    </div>
  );
}

export function PageLoading() {
  return (
    <div className="page-loading" role="status" aria-label="正在载入页面">
      <div className="page-loading-head" aria-hidden="true">
        <span className="sk-bar sk-bar-label" />
        <span className="sk-bar page-loading-title" />
        <span className="sk-bar page-loading-sub" />
      </div>
      <div className="video-grid" aria-hidden="true">
        {Array.from({ length: 4 }, (_, i) => (
          <div className="video-card skeleton" key={i}>
            <div className="thumb" />
            <div className="sk-title">
              <span />
              <span />
            </div>
            <div className="sk-meta" />
          </div>
        ))}
      </div>
    </div>
  );
}

export function ListRowsSkeleton({
  rows = 4,
  className = "",
}: {
  rows?: number;
  className?: string;
}) {
  return (
    <div className={`list-skeleton${className ? ` ${className}` : ""}`} role="status" aria-label="正在读取">
      {Array.from({ length: rows }, (_, i) => (
        <div className="list-skeleton-row" key={i} aria-hidden="true">
          <span className="list-skeleton-avatar" />
          <span className="list-skeleton-copy">
            <i />
            <i />
          </span>
        </div>
      ))}
    </div>
  );
}

export function FormSkeleton({ label = "正在读取稿件" }: { label?: string }) {
  return (
    <div className="form-skeleton" role="status" aria-label={label}>
      <div className="form-skeleton-card" aria-hidden="true">
        <span className="sk-bar" style={{ width: "22%" }} />
        <div className="form-skeleton-media">
          <span className="form-skeleton-thumb" />
          <div className="form-skeleton-lines">
            <span className="sk-bar" style={{ width: "72%" }} />
            <span className="sk-bar" style={{ width: "44%" }} />
            <span className="sk-bar" style={{ width: "88%" }} />
            <span className="sk-bar" style={{ width: "62%" }} />
          </div>
        </div>
      </div>
      <div className="form-skeleton-card" aria-hidden="true">
        <span className="sk-bar" style={{ width: "28%" }} />
        {[24, 18, 26, 20].map((labelWidth, i) => (
          <div className="form-skeleton-field" key={i}>
            <span className="sk-bar" style={{ width: `${labelWidth}%` }} />
            <span className="form-skeleton-input" />
          </div>
        ))}
      </div>
    </div>
  );
}

export function TableSkeleton({
  rows = 6,
  label = "正在读取",
}: {
  rows?: number;
  label?: string;
}) {
  return (
    <div className="table-skeleton" role="status" aria-label={label}>
      {Array.from({ length: rows }, (_, i) => (
        <div className="table-skeleton-row" key={i} aria-hidden="true">
          <span className="table-skeleton-check" />
          <span className="sk-bar" style={{ width: `${12 + ((i * 5) % 10)}%` }} />
          <span className="sk-bar" style={{ width: `${18 + ((i * 4) % 12)}%` }} />
          <span className="sk-bar" style={{ width: "9%" }} />
          <span className="sk-bar" style={{ width: "7%" }} />
        </div>
      ))}
    </div>
  );
}

export function InlineError({
  message,
  onRetry,
  busy = false,
}: {
  message: string;
  onRetry?: () => void;
  busy?: boolean;
}) {
  return (
    <div className="inline-error" role="alert">
      <AlertCircle size={15} strokeWidth={1.7} aria-hidden="true" />
      <span>{message}</span>
      {onRetry && (
        <button type="button" className="btn btn-quiet" onClick={onRetry} disabled={busy}>
          <RefreshCw size={12} strokeWidth={1.7} className={busy ? "spin" : ""} />
          {busy ? "重试中" : "重试"}
        </button>
      )}
    </div>
  );
}

export function LoadError({
  title,
  message,
  onRetry,
  children,
}: {
  title: string;
  message: string;
  onRetry?: () => void;
  children?: ReactNode;
}) {
  return (
    <div className="empty-block load-error" role="alert">
      <AlertCircle size={24} strokeWidth={1.5} />
      <h2>{title}</h2>
      <p>{message}</p>
      <div className="load-error-actions">
        {onRetry && (
          <button type="button" className="btn" onClick={onRetry}>
            <RefreshCw size={13} strokeWidth={1.7} />
            重试
          </button>
        )}
        {children}
      </div>
    </div>
  );
}
