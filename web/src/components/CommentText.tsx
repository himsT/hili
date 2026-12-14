import { useMemo } from "react";
import type { Emoji } from "../lib/api";

const tokenPattern = /:([A-Za-z0-9_\-\u4e00-\u9fa5]{1,32}):/gu;

export function CommentText({ content, emojis }: { content: string; emojis: Emoji[] }) {
  const map = useMemo(() => {
    const out = new Map<string, Emoji>();
    for (const item of emojis) {
      if (!out.has(item.name)) out.set(item.name, item);
    }
    return out;
  }, [emojis]);

  const parts = content.split(tokenPattern);
  return (
    <p>
      {parts.map((part, index) => {
        if (index % 2 === 0) return part;
        const emoji = map.get(part);
        if (!emoji) return `:${part}:`;
        return (
          <img
            key={`${emoji.id}-${index}`}
            className="comment-emoji"
            src={emoji.url}
            alt={emoji.name}
            title={emoji.name}
            loading="lazy"
            decoding="async"
            referrerPolicy="no-referrer"
          />
        );
      })}
    </p>
  );
}
