import { useMemo } from "react";
import type { Emoji } from "../lib/api";

const tokenPattern = /:([A-Za-z0-9_\-\u4e00-\u9fa5]{1,32}):/gu;

type Props = {
  content: string;
  emojis: Emoji[];
  onAddEmoji?: (emoji: Emoji) => void;
  addingEmojiId?: number | null;
};

export function CommentText({ content, emojis, onAddEmoji, addingEmojiId }: Props) {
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
        const image = (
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
        if (!onAddEmoji || emoji.is_mine) return image;
        return (
          <button
            key={`${emoji.id}-${index}`}
            type="button"
            className="comment-emoji-add"
            disabled={addingEmojiId === emoji.id}
            onClick={() => onAddEmoji(emoji)}
            title={`添加到我的表情 :${emoji.name}:`}
            aria-label={`添加表情 ${emoji.name}`}
          >
            <img
              className="comment-emoji"
              src={emoji.url}
              alt={emoji.name}
              title={`:${emoji.name}:`}
              loading="lazy"
              decoding="async"
              referrerPolicy="no-referrer"
            />
          </button>
        );
      })}
    </p>
  );
}
