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
