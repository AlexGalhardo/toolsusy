import { useCallback, useEffect, useRef, useState } from "react";

import ConversionQueue, { type Job } from "./ConversionQueue";
import Icon from "./Icon";
import { formatBytes } from "../lib/conversions";
import { submitSprite, type ResultFile } from "../lib/sprite";
import { useToolRuns } from "../lib/toolRun";

/**
 * The upload, submit, watch and download flow both sprite pages share.
 *
 * It delegates the upload/SSE lifecycle to useToolRuns so upload aborts,
 * duplicate upload-id exclusion, and unmount cleanup live in one place, and
 * adds the per-run busy flag, problem line, and multi-file output list the
 * sprite pages display.
 */
export interface SpriteRun {
  jobs: Job[];
  /** files are the finished outputs of the newest run, newest first. */
  files: Record<string, ResultFile[]>;
  busy: boolean;
  problem?: string;
  /** run uploads the file and submits it with these options. */
  run: (file: File, options: Record<string, unknown>) => Promise<void>;
  patch: (key: string, changes: Partial<Job>) => void;
  remove: (key: string) => void;
}

const spriteFields = [
  "options.mode",
  "options.layout",
  "options.cell_w",
  "options.cell_h",
  "options.rows",
  "options.metadata",
  "options.extrude",
  "options.background",
  "options",
];

/** useSpriteRun wires the flow for one sprite tool. */
export function useSpriteRun(tool: string, tusPath: string): SpriteRun {
  const [files, setFiles] = useState<Record<string, ResultFile[]>>({});
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const mounted = useRef(true);

  useEffect(() => {
    mounted.current = true;

    return () => {
      mounted.current = false;
    };
  }, []);

  const defaultSubmit = useCallback((fileID: string) => submitSprite(tool, fileID, {}), [tool]);

  const onResults = useCallback((key: string, out: ResultFile[]) => {
    setFiles((current) => ({ ...current, [key]: out }));
  }, []);

  const onRemove = useCallback((key: string) => {
    setFiles((current) => {
      const next = { ...current };
      delete next[key];

      return next;
    });
  }, []);

  const onError = useCallback((message: string) => {
    setProblem(message);
  }, []);

  const { jobs, start, patch, remove } = useToolRuns(tusPath, defaultSubmit, spriteFields, {
    onResults,
    onRemove,
    onError,
  });

  const run = useCallback(
    async (file: File, options: Record<string, unknown>) => {
      setBusy(true);
      setProblem(undefined);

      try {
        await start(file, (fileID) => submitSprite(tool, fileID, options));
      } finally {
        if (mounted.current) {
          setBusy(false);
        }
      }
    },
    [start, tool],
  );

  return { jobs, files, busy, problem, run, patch, remove };
}

/** SpriteResults lists a finished conversion's files, and shows the sheet
 *  when one of them is the sheet. */
export function SpriteResults({
  jobs,
  files,
  onChange,
  onRemove,
  preview,
}: {
  jobs: Job[];
  files: Record<string, ResultFile[]>;
  onChange: (key: string, changes: Partial<Job>) => void;
  onRemove: (key: string) => void;
  /** preview shows the first PNG result inline, which is the packed sheet. */
  preview?: boolean;
}): React.ReactElement {
  return (
    <>
      <ConversionQueue jobs={jobs} onChange={onChange} onRemove={onRemove} />

      {jobs.map((job) => {
        const out = files[job.key] ?? [];

        if (out.length === 0) {
          return null;
        }

        const sheet = preview ? out.find((f) => f.mime === "image/png") : undefined;

        return (
          <section key={job.key} className="mt-6">
            <h2 className="text-lg font-medium">Results</h2>
            <p className="mt-1 text-sm text-ink-faint">
              Every file has to be downloaded before the result expires.
            </p>

            {sheet ? (
              <div className="mt-3 overflow-hidden rounded-panel border border-edge bg-sunken p-3">
                <img
                  src={sheet.url}
                  alt="The packed sprite sheet"
                  className="mx-auto block max-h-96 w-auto max-w-full"
                  style={{ imageRendering: "pixelated" }}
                />
              </div>
            ) : null}

            <ul className="mt-3 grid gap-2 sm:grid-cols-2">
              {out.map((file) => (
                <li
                  key={file.url}
                  className="rounded-panel border border-edge bg-raised px-3 py-2 text-sm"
                >
                  <a
                    href={file.url}
                    download
                    className="flex items-center gap-2 truncate font-medium text-signal hover:underline"
                  >
                    <Icon name="download" className="size-4 shrink-0" />
                    {file.name}
                  </a>
                  <span className="tabular block text-xs text-ink-faint">
                    {formatBytes(file.size_bytes)}
                  </span>
                </li>
              ))}
            </ul>
          </section>
        );
      })}
    </>
  );
}
