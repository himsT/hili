import { Check } from "lucide-react";
import {
  SPACE_THEMES,
  backgroundStyle,
  spaceThemeMatches,
  type SpaceTheme,
} from "../lib/spaceThemes";

type Props = {
  upper: string;
  lower: string;
  overall: string;
  onApply: (theme: SpaceTheme) => void;
  compact?: boolean;
};

export function SpaceThemePicker({ upper, lower, overall, onApply, compact = false }: Props) {
  return (
    <div className={`space-theme-block${compact ? " space-theme-block--compact" : ""}`}>
      {!compact && (
        <div className="space-theme-head">
          <span>快速主题</span>
          <span className="hint">一键套用，再逐层微调</span>
        </div>
      )}
      <div className="space-theme-grid" role="group" aria-label="空间主题">
        {SPACE_THEMES.map((theme) => {
          const active = spaceThemeMatches(theme, upper, lower, overall);
          const upperStyle = theme.upper
            ? backgroundStyle(theme.upper)
            : theme.overall
              ? { background: "transparent" }
              : undefined;
          const lowerStyle = theme.lower
            ? backgroundStyle(theme.lower)
            : theme.overall
              ? { background: "transparent" }
              : undefined;
          return (
            <button
              key={theme.id}
              type="button"
              className="space-theme-card"
              data-active={active}
              aria-pressed={active}
              aria-label={`${theme.name}主题：${theme.note}`}
              onClick={() => onApply(theme)}
            >
              <span
                className="space-theme-swatch"
                style={backgroundStyle(theme.overall) ?? { background: "#fff" }}
                aria-hidden="true"
              >
                <i className="space-theme-upper" style={upperStyle} />
                <i className="space-theme-lower" style={lowerStyle} />
                {active && (
                  <span className="space-theme-check">
                    <Check size={11} strokeWidth={2.4} />
                  </span>
                )}
              </span>
              <span className="space-theme-copy">
                <strong>{theme.name}</strong>
                <small>{theme.note}</small>
              </span>
            </button>
          );
        })}
      </div>
    </div>
  );
}
