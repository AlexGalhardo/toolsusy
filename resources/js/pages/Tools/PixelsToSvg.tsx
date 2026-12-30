import { Head } from "@inertiajs/react";
import { useCallback, useState } from "react";

import ConversionQueue from "../../components/ConversionQueue";
import DropZone from "../../components/DropZone";
import GoBackButton from "../../components/GoBackButton";
import Icon from "../../components/Icon";
import { submitPixelSVG, type PixelSVGOptions } from "../../lib/conversions";
import { useToolRuns } from "../../lib/toolRun";

interface Props {
  tool: { name: string; title: string; summary: string; in: string[]; out: string[] };
  maxBytes: number;
  tusPath: string;
  modes: string[];
  alphas: string[];
}

/**
 * The pixel-art to SVG tool.
 *
 * The shape of the flow is upload, submit, watch, download — and every step is
 * the server's to decide. The page holds the list of rows and nothing else:
 * progress, status and the failure message all come from the conversion the
 * server reports, so the page cannot disagree with the API about what
 * happened.
 */
export default function PixelsToSvg({
  tool,
  maxBytes,
  tusPath,
  modes,
  alphas,
}: Props): React.ReactElement {
  const [options, setOptions] = useState<PixelSVGOptions>({ mode: "rect", alpha: "opacity" });

  const submit = useCallback((fileID: string) => submitPixelSVG(fileID, options), [options]);

  const { jobs, start, patch, remove } = useToolRuns(tusPath, submit, ["options.mode"]);

  return (
    <>
      <Head title={tool.title} />

      <div className="max-w-[70ch]">
        <div className="flex items-start gap-3">
          <GoBackButton />
          <div>
            <h1 className="text-3xl font-semibold tracking-tight">{tool.title}</h1>
            <p className="mt-3 text-ink-soft">{tool.summary}</p>
            <p className="tabular mt-2 text-xs text-ink-faint">
              {tool.in.join(" · ")} <span aria-hidden="true">&rarr;</span>
              <span className="sr-only">to</span> {tool.out.join(" · ")}
            </p>
          </div>
        </div>
      </div>

      <div className="mt-8">
        <DropZone
          accept={["image/png", "image/gif", "image/bmp", "image/jpeg"]}
          maxBytes={maxBytes}
          onFiles={(files) => files.forEach((file) => void start(file))}
        />
      </div>

      <Options options={options} onChange={setOptions} modes={modes} alphas={alphas} />

      <ConversionQueue jobs={jobs} onChange={patch} onRemove={remove} />
    </>
  );
}

/** Options is the tool's own settings. Every one has a server-side default, so
 *  nothing here is required and the panel starts collapsed: the common case is
 *  dropping a sprite and getting an SVG. */
function Options({
  options,
  onChange,
  modes,
  alphas,
}: {
  options: PixelSVGOptions;
  onChange: (options: PixelSVGOptions) => void;
  modes: string[];
  alphas: string[];
}): React.ReactElement {
  const describe: Record<string, string> = {
    square: "One shape per pixel. Largest file, exact.",
    rect: "Merged rectangles. Smallest and fastest.",
    contour: "Traced outlines. Fewest shapes, smooth edges.",
    opacity: "Keep partial transparency.",
    drop: "Remove anything not fully opaque.",
  };

  return (
    <details className="mt-6 rounded-panel border border-edge bg-raised">
      <summary className="flex cursor-pointer items-center gap-2 px-4 py-3 text-sm font-medium">
        <Icon name="sliders" className="size-4 text-ink-faint" />
        Options
        <span className="text-ink-faint">— every one has a sensible default</span>
      </summary>

      <div className="grid gap-6 border-t border-edge px-4 py-4 sm:grid-cols-2">
        <fieldset>
          <legend className="label">Geometry</legend>
          <div className="mt-2 space-y-2">
            {modes.map((mode) => (
              <label key={mode} className="flex items-start gap-2 text-sm">
                <input
                  type="radio"
                  name="mode"
                  value={mode}
                  checked={options.mode === mode}
                  onChange={() => onChange({ ...options, mode: mode as PixelSVGOptions["mode"] })}
                  className="mt-1"
                />
                <span>
                  <span className="font-medium">{mode}</span>
                  <span className="block text-ink-faint">{describe[mode]}</span>
                </span>
              </label>
            ))}
          </div>
        </fieldset>

        <fieldset>
          <legend className="label">Transparency</legend>
          <div className="mt-2 space-y-2">
            {alphas.map((alpha) => (
              <label key={alpha} className="flex items-start gap-2 text-sm">
                <input
                  type="radio"
                  name="alpha"
                  value={alpha}
                  checked={options.alpha === alpha}
                  onChange={() => onChange({ ...options, alpha: alpha as PixelSVGOptions["alpha"] })}
                  className="mt-1"
                />
                <span>
                  <span className="font-medium">{alpha}</span>
                  <span className="block text-ink-faint">{describe[alpha]}</span>
                </span>
              </label>
            ))}
          </div>
        </fieldset>
      </div>
    </details>
  );
}
