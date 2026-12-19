import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { Check, Copy, Eye, EyeOff, X } from "lucide-react";

// AvatarImage falls back to the first character instead of showing a broken
// image when the stored avatar URL no longer resolves.
export function AvatarImage({
  src,
  name,
  className,
  fallbackClassName = className,
  eager = false,
}: {
  src: string | null | undefined;
  name: string;
  className: string;
  fallbackClassName?: string;
  eager?: boolean;
}) {
  const [failed, setFailed] = useState(false);
  const initial = [...name][0]?.toUpperCase() ?? "?";

  useEffect(() => {
    setFailed(false);
  }, [src]);

  if (!src || failed) {
    return <span className={fallbackClassName}>{initial}</span>;
  }
  return (
    <img
      className={className}
      src={src}
      alt=""
      loading={eager ? "eager" : "lazy"}
      decoding="async"
      referrerPolicy="no-referrer"
      onError={() => setFailed(true)}
    />
  );
}

export function Avatar({ name, size = 34 }: { name: string; size?: number }) {
  const ch = [...name][0]?.toUpperCase() ?? "?";
  return (
    <span
      className="avatar"
      style={{ width: size, height: size, fontSize: Math.max(11, size * 0.36) }}
      aria-hidden="true"
    >
      {ch}
    </span>
  );
}

export function PasswordInput({
  id,
  value,
  onChange,
  autoComplete,
  placeholder,
  ariaLabel,
  autoFocus = false,
  disabled = false,
  maxLength,
  className,
}: {
  id?: string;
  value: string;
  onChange: (value: string) => void;
  autoComplete?: string;
  placeholder?: string;
  ariaLabel?: string;
  autoFocus?: boolean;
  disabled?: boolean;
  maxLength?: number;
  className?: string;
}) {
  const [show, setShow] = useState(false);
  return (
    <div className={`input-affix${className ? ` ${className}` : ""}`}>
      <input
        id={id}
        className="input"
        type={show ? "text" : "password"}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        autoComplete={autoComplete}
        placeholder={placeholder}
        aria-label={ariaLabel}
        autoFocus={autoFocus}
        disabled={disabled}
        maxLength={maxLength}
      />
      <button
        type="button"
        onClick={() => setShow((v) => !v)}
        aria-label={show ? "隐藏密码" : "显示密码"}
        aria-pressed={show}
        title={show ? "隐藏密码" : "显示密码"}
        disabled={disabled}
      >
        {show ? <EyeOff size={16} strokeWidth={1.6} /> : <Eye size={16} strokeWidth={1.6} />}
      </button>
    </div>
  );
}

export function Modal({
  title,
  children,
  onClose,
  wide,
  size,
  className,
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
  wide?: boolean;
  size?: "wide" | "xl";
  className?: string;
}) {
  const modalSize = size ?? (wide ? "wide" : undefined);
  const modalRef = useRef<HTMLDivElement>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;
  const returnFocusRef = useRef<HTMLElement | null>(null);

  useEffect(() => {
    const modal = modalRef.current;
    returnFocusRef.current =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;
    if (modal && !modal.contains(document.activeElement)) {
      modal.focus({ preventScroll: true });
    }
    const focusable = () =>
      modal
        ? Array.from(
            modal.querySelectorAll<HTMLElement>(
              'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
            ),
          ).filter((el) => el.getClientRects().length > 0)
        : [];
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        onCloseRef.current();
        return;
      }
      if (e.key !== "Tab" || !modal) return;
      const items = focusable();
      if (items.length === 0) {
        e.preventDefault();
        modal.focus({ preventScroll: true });
        return;
      }
      const first = items[0];
      const last = items[items.length - 1];
      const active = document.activeElement;
      if (e.shiftKey) {
        if (active === first || !modal.contains(active) || active === modal) {
          e.preventDefault();
          last.focus();
        }
      } else if (active === last) {
        e.preventDefault();
        first.focus();
      }
    };
    document.addEventListener("keydown", onKey);
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = prev;
      const target = returnFocusRef.current;
      if (target && document.contains(target)) target.focus({ preventScroll: true });
    };
  }, []);

  return createPortal(
    <div
      className="modal-backdrop"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        ref={modalRef}
        className={`modal${modalSize ? ` modal-${modalSize}` : ""}${className ? ` ${className}` : ""}`}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        tabIndex={-1}
      >
        <div className="modal-head">
          <h2>{title}</h2>
          <button className="icon-btn" onClick={onClose} aria-label="关闭">
            <X size={18} strokeWidth={1.6} />
          </button>
        </div>
        {children}
      </div>
    </div>,
    document.body,
  );
}

export function useToast() {
  const [toast, setToast] = useState<{ message: string; kind: "info" | "error" } | null>(null);
  useEffect(() => {
    if (!toast) return;
    const t = window.setTimeout(() => setToast(null), 3200);
    return () => window.clearTimeout(t);
  }, [toast]);

  const dismiss = useCallback(() => setToast(null), []);
  const node = toast ? createPortal(
    <div
      className="toast"
      data-kind={toast.kind}
      role={toast.kind === "error" ? "alert" : "status"}
    >
      <span className="toast-message">{toast.message}</span>
      <button type="button" className="toast-close" onClick={dismiss} aria-label="关闭提示">
        <X size={13} strokeWidth={1.8} />
      </button>
    </div>,
    document.body,
  ) : null;

  const show = useCallback((message: string) => setToast({ message, kind: "info" }), []);
  const showError = useCallback((message: string) => setToast({ message, kind: "error" }), []);

  return useMemo(() => ({ node, show, showError }), [node, show, showError]);
}

export function CopyButton({ value, label = "复制" }: { value: string; label?: string }) {
  const [done, setDone] = useState(false);
  return (
    <button
      className="btn btn-quiet"
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value);
        } catch {
          const el = document.createElement("textarea");
          el.value = value;
          document.body.appendChild(el);
          el.select();
          document.execCommand("copy");
          el.remove();
        }
        setDone(true);
        window.setTimeout(() => setDone(false), 1600);
      }}
    >
      {done ? <Check size={14} strokeWidth={1.8} /> : <Copy size={14} strokeWidth={1.6} />}
      {done ? "已复制" : label}
    </button>
  );
}

export function ErrorLine({ children }: { children: ReactNode }) {
  if (!children) return null;
  return <p className="error-text" role="alert">{children}</p>;
}
