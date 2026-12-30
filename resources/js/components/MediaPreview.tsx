import { useState } from "react";

import Icon from "./Icon";
import { isPreviewableImage, isPreviewablePDF, printMedia } from "../lib/print";

interface Props {
  src: string;
  name: string;
  mime?: string;
  label?: string;
  compact?: boolean;
}

/**
 * MediaPreview renders an inline preview for images and PDFs (both during
 * upload and on processed results) alongside a direct Print button.
 */
export default function MediaPreview({
  src,
  name,
  mime,
  label,
  compact = false,
}: Props): React.ReactElement | null {
  const [expanded, setExpanded] = useState(false);

  const isImg = isPreviewableImage(mime, name);
  const isPdf = !isImg && isPreviewablePDF(mime, name);

  if (!src || (!isImg && !isPdf)) {
    return null;
  }

  return (
    <div className="mt-3 rounded-panel border border-edge bg-sunken/60 p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <Icon name={isImg ? "image" : "document"} className="size-4 shrink-0 text-signal" />
          {label ? (
            <span className="rounded border border-edge bg-raised px-1.5 py-0.5 text-[0.6875rem] font-medium text-ink-soft">
              {label}
            </span>
          ) : null}
          <span className="truncate text-xs font-medium text-ink" title={name}>
            {name}
          </span>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => setExpanded((v) => !v)}
            className="inline-flex items-center gap-1 rounded-field border border-edge bg-raised px-2 py-1 text-xs font-medium text-ink-soft transition-colors duration-100 hover:bg-surface hover:text-ink"
          >
            <Icon name="eye" className="size-3.5" />
            {expanded ? "Compact" : "Expand"}
          </button>

          <button
            type="button"
            onClick={() => printMedia(src, isImg ? "image" : "pdf", name)}
            className="inline-flex items-center gap-1 rounded-field border border-edge bg-raised px-2 py-1 text-xs font-medium text-ink transition-colors duration-100 hover:bg-surface"
          >
            <Icon name="printer" className="size-3.5" />
            Print
          </button>
        </div>
      </div>

      <div className="mt-2.5 overflow-hidden rounded-field border border-edge bg-raised">
        {isImg ? (
          <img
            src={src}
            alt={`Preview of ${name}`}
            className={`mx-auto w-full object-contain ${
              expanded ? "max-h-[34rem]" : compact ? "max-h-40" : "max-h-64"
            }`}
          />
        ) : (
          <iframe
            src={src}
            title={`PDF preview of ${name}`}
            className={`w-full border-0 bg-white ${
              expanded ? "h-[36rem]" : compact ? "h-56" : "h-80"
            }`}
          />
        )}
      </div>
    </div>
  );
}
