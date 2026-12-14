import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { Smile } from "lucide-react";
import type { Emoji } from "../lib/api";

export function EmojiPicker({
  emojis,
  onPick,
}: {
  emojis: Emoji[];
  onPick: (name: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const wrap = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => {
      if (wrap.current && !wrap.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);

  if (emojis.length === 0) {
    return (
      <Link to="/settings#emoji" className="emoji-add">
        添加表情
      </Link>
    );
  }

  return (
    <div className="emoji-picker" ref={wrap}>
      <button type="button" className="btn btn-quiet" onClick={() => setOpen((v) => !v)}>
        <Smile size={14} strokeWidth={1.7} />
        表情
      </button>
      {open && (
        <div className="emoji-pop" role="listbox" aria-label="表情">
          {emojis.map((emoji) => (
            <button
              key={emoji.id}
              type="button"
              role="option"
              title={`:${emoji.name}:`}
              onClick={() => {
                onPick(emoji.name);
                setOpen(false);
              }}
            >
              <img src={emoji.url} alt={emoji.name} loading="lazy" decoding="async" referrerPolicy="no-referrer" />
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
