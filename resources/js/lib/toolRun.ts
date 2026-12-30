import { useCallback, useEffect, useRef, useState } from "react";

import { type Job } from "../components/ConversionQueue";
import {
  ApiError,
  cancel,
  final,
  results,
  show,
  uploads,
  watch,
  type Conversion,
  type ResultFile,
  type Status,
} from "./conversions";
import { upload, UploadError } from "./upload";

/**
 * useToolRuns is the upload, submit, watch and download flow every conversion
 * tool shares.
 *
 * The caller supplies a `submit` function turning an upload id into a
 * conversion. Everything else — the rows, the upload abort controllers, the
 * duplicate-upload-id exclusion, the progress stream, unmount cleanup, error
 * wording and signed download links — lives here in one place.
 */
export interface ToolRuns {
  /** jobs are the rows to render, newest first. */
  jobs: Job[];
  /** start uploads one file and submits it. A per-call submit override lets
   *  callers like sprite pages bind options at click time. */
  start: (
    file: File,
    submitOverride?: (fileID: string) => Promise<Conversion>,
  ) => Promise<void>;
  /** patch updates one row, which ConversionQueue needs for its own controls. */
  patch: (key: string, changes: Partial<Job>) => void;
  /** remove drops a row, aborts any in-flight upload, and stops watching it. */
  remove: (key: string) => void;
}

export interface ToolRunOptions {
  /** onResults receives all signed outputs for a finished conversion (for
   *  multi-file tools such as split or sprite sheets). */
  onResults?: (key: string, files: ResultFile[]) => void;
  /** onRemove runs when a row is dismissed, letting callers drop side state
   *  keyed by job key. */
  onRemove?: (key: string) => void;
  /** onError reports an upload or submission error message for callers that
   *  also mirror the latest failure beside a submit button. */
  onError?: (message: string) => void;
}

export interface ToolRunnerDeps {
  tusPath: string;
  submit: (fileID: string) => Promise<Conversion>;
  fields: string[];
  prepend: (job: Job) => void;
  patch: (key: string, changes: Partial<Job>) => void;
  drop: (key: string) => void;
  onResults?: (key: string, files: ResultFile[]) => void;
  onRemove?: (key: string) => void;
  onError?: (message: string) => void;
}

export interface ToolRunner {
  start: (
    file: File,
    submitOverride?: (fileID: string) => Promise<Conversion>,
  ) => Promise<void>;
  remove: (key: string) => void;
  dispose: () => void;
  isMounted: () => boolean;
}

/** nextKey gives each run its own row, so converting the same file twice is
 *  two rows rather than one that overwrites itself. */
let nextKey = 0;

/**
 * createToolRunner holds the imperative lifecycle (upload AbortControllers,
 * SSE watchers, claimed upload IDs, cancellation and unmount guards) outside
 * React so it can be exercised directly in unit tests as well as by
 * useToolRuns.
 */
export function createToolRunner(getDeps: () => ToolRunnerDeps): ToolRunner {
  let mounted = true;
  const uploadsInFlight = new Map<string, AbortController>();
  const watchers = new Map<string, () => void>();
  const previewURLs = new Map<string, string>();
  const cancelled = new Set<string>();
  const claimedIds = new Set<string>();

  const revokePreview = (key: string): void => {
    const url = previewURLs.get(key);
    if (url) {
      previewURLs.delete(key);
      if (typeof URL !== "undefined" && typeof URL.revokeObjectURL === "function") {
        URL.revokeObjectURL(url);
      }
    }
  };

  const isActive = (key: string): boolean => mounted && !cancelled.has(key);

  const safePatch = (key: string, changes: Partial<Job>): void => {
    if (!mounted) {
      return;
    }

    getDeps().patch(key, changes);
  };

  /** settle fetches the signed download links once a conversion has finished.
   *  The link can only be signed by the server, and it is signed when asked,
   *  so it is never older than the request. */
  const settle = async (key: string, id: string, status: Status): Promise<void> => {
    if (status !== "finished" || !isActive(key)) {
      return;
    }

    try {
      const body = await results(id);

      if (!isActive(key)) {
        return;
      }

      safePatch(key, {
        download: body.data[0]?.url,
        resultName: body.data[0]?.name,
        resultMime: body.data[0]?.mime,
      });
      getDeps().onResults?.(key, body.data);
    } catch {
      // The row still says "done" and a reload will fetch the link. A
      // failure here must not claim the conversion failed.
    }
  };

  /** follow subscribes to a conversion and keeps its row in step. */
  const follow = (key: string, conversion: Conversion): void => {
    if (!isActive(key)) {
      return;
    }

    const stop = watch(
      conversion.id,
      (event) => {
        if (!isActive(key)) {
          stop();
          watchers.delete(key);

          return;
        }

        safePatch(key, {
          stage: event.status,
          conversion: {
            ...conversion,
            status: event.status,
            progress: event.progress,
            phase: event.phase,
          },
          // Only a running event's message is kept as note: the final event
          // carries a generic status sentence that would otherwise overwrite
          // the frame count or packing efficiency.
          ...(event.status === "running" && event.message ? { note: event.message } : {}),
          error: event.status === "error" ? event.message : undefined,
        });

        if (!final(event.status)) {
          return;
        }

        watchers.delete(key);

        // The stream carries progress, not sizes: re-read the conversion so
        // the before and after figures and authoritative note are the server's.
        void show(conversion.id)
          .then((fresh) => {
            if (!isActive(key)) {
              return;
            }

            safePatch(key, {
              conversion: fresh,
              stage: fresh.status,
              note: fresh.note || undefined,
              error: fresh.error_message || undefined,
            });

            return settle(key, fresh.id, fresh.status);
          })
          .catch(() => undefined);
      },
      (err) => {
        if (!isActive(key)) {
          return;
        }

        safePatch(key, { error: err.message });
      },
    );

    if (!isActive(key)) {
      stop();

      return;
    }

    watchers.set(key, stop);
  };

  const remove = (key: string): void => {
    cancelled.add(key);
    uploadsInFlight.get(key)?.abort();
    uploadsInFlight.delete(key);
    watchers.get(key)?.();
    watchers.delete(key);
    revokePreview(key);

    if (mounted) {
      getDeps().drop(key);
      getDeps().onRemove?.(key);
    }
  };

  const start = async (
    file: File,
    submitOverride?: (fileID: string) => Promise<Conversion>,
  ): Promise<void> => {
    if (!mounted) {
      return;
    }

    const { tusPath, submit, fields } = getDeps();
    const runSubmit = submitOverride ?? submit;
    const key = `job-${nextKey++}`;
    const controller = new AbortController();
    uploadsInFlight.set(key, controller);

    let previewUrl: string | undefined;
    if (typeof URL !== "undefined" && typeof URL.createObjectURL === "function") {
      try {
        previewUrl = URL.createObjectURL(file);
        previewURLs.set(key, previewUrl);
      } catch {
        previewUrl = undefined;
      }
    }

    getDeps().prepend({
      key,
      name: file.name,
      sizeIn: file.size,
      stage: "uploading",
      sent: 0,
      previewUrl,
      previewMime: file.type,
      cancelUpload: () => {
        cancelled.add(key);
        controller.abort();
      },
    });

    const uploadOutcome = await send(file, tusPath, controller, (sent) => {
      if (isActive(key)) {
        safePatch(key, { sent });
      }
    });

    uploadsInFlight.delete(key);

    if (!uploadOutcome.ok) {
      if (uploadOutcome.cancelled) {
        if (mounted) {
          safePatch(key, { stage: "cancelled" });
        }

        return;
      }

      if (mounted) {
        safePatch(key, { stage: "error", error: uploadOutcome.error });
        getDeps().onError?.(uploadOutcome.error);
      }

      return;
    }

    if (!isActive(key)) {
      return;
    }

    safePatch(key, { stage: "submitting" });

    try {
      const stored = await findUpload(file, claimedIds);

      if (!isActive(key)) {
        return;
      }

      if (!stored) {
        const message = "The upload was stored but could not be found again.";
        safePatch(key, { stage: "error", error: message });
        getDeps().onError?.(message);

        return;
      }

      const conversion = await runSubmit(stored);

      if (!isActive(key)) {
        if (cancelled.has(key)) {
          void cancel(conversion.id).catch(() => undefined);
        }

        return;
      }

      safePatch(key, { stage: conversion.status, conversion });
      follow(key, conversion);
    } catch (err) {
      if (!isActive(key)) {
        return;
      }

      const message = startFailure(err, fields);
      safePatch(key, { stage: "error", error: message });
      getDeps().onError?.(message);
    }
  };

  const dispose = (): void => {
    mounted = false;

    for (const controller of uploadsInFlight.values()) {
      controller.abort();
    }

    uploadsInFlight.clear();

    for (const stop of watchers.values()) {
      stop();
    }

    watchers.clear();

    for (const key of Array.from(previewURLs.keys())) {
      revokePreview(key);
    }
  };

  return { start, remove, dispose, isMounted: () => mounted };
}

/**
 * useToolRuns wires the flow for one tool.
 *
 * `submit` is called with the id of the stored upload and must return the
 * conversion the server created. `fields` names the option fields whose
 * validation errors should be surfaced on the row: a 422 carries them per
 * field, and showing "That is not a format this server can write" beats
 * showing "the conversion could not be started".
 */
export function useToolRuns(
  tusPath: string,
  submit: (fileID: string) => Promise<Conversion>,
  fields: string[] = [],
  options: ToolRunOptions = {},
): ToolRuns {
  const [jobs, setJobs] = useState<Job[]>([]);

  const prepend = useCallback((job: Job) => {
    setJobs((current) => [job, ...current]);
  }, []);

  const patch = useCallback((key: string, changes: Partial<Job>) => {
    setJobs((current) => current.map((job) => (job.key === key ? { ...job, ...changes } : job)));
  }, []);

  const drop = useCallback((key: string) => {
    setJobs((current) => current.filter((job) => job.key !== key));
  }, []);

  const depsRef = useRef<ToolRunnerDeps>({
    tusPath,
    submit,
    fields,
    prepend,
    patch,
    drop,
    onResults: options.onResults,
    onRemove: options.onRemove,
    onError: options.onError,
  });

  depsRef.current = {
    tusPath,
    submit,
    fields,
    prepend,
    patch,
    drop,
    onResults: options.onResults,
    onRemove: options.onRemove,
    onError: options.onError,
  };

  const runnerRef = useRef<ToolRunner | null>(null);

  if (runnerRef.current === null || !runnerRef.current.isMounted()) {
    runnerRef.current = createToolRunner(() => depsRef.current);
  }

  useEffect(() => {
    if (runnerRef.current === null || !runnerRef.current.isMounted()) {
      runnerRef.current = createToolRunner(() => depsRef.current);
    }

    const runner = runnerRef.current;

    return () => {
      runner.dispose();
    };
  }, []);

  const start = useCallback(
    (file: File, submitOverride?: (fileID: string) => Promise<Conversion>) =>
      runnerRef.current!.start(file, submitOverride),
    [],
  );

  const remove = useCallback((key: string) => {
    runnerRef.current?.remove(key);
  }, []);

  return { jobs, start, patch, remove };
}

type SendOutcome =
  | { ok: true }
  | { ok: false; cancelled: true }
  | { ok: false; cancelled: false; error: string };

/** send uploads the file and reports whether it got there. */
async function send(
  file: File,
  tusPath: string,
  controller: AbortController,
  onSent: (sent: number) => void,
): Promise<SendOutcome> {
  try {
    await upload({
      endpoint: tusPath,
      file,
      signal: controller.signal,
      onProgress: ({ sent }) => onSent(sent),
    });

    return { ok: true };
  } catch (err) {
    if (err instanceof DOMException && err.name === "AbortError") {
      return { ok: false, cancelled: true };
    }

    return {
      ok: false,
      cancelled: false,
      error:
        err instanceof UploadError
          ? err.message
          : "The upload did not finish. Check your connection and try again.",
    };
  }
}

/**
 * findUpload reads back the id of the upload just sent.
 *
 * The tus protocol has no response body, so the id has to be found: the
 * newest unclaimed upload whose size and name stem match what was sent. The
 * listing is newest first, and the server sanitises the name and forces the
 * extension to the type it detected, which is why the stem is compared rather
 * than the whole name.
 *
 * Passing a shared `claimedIds` set ensures two concurrent uploads of files
 * with the same name and size never claim the same server upload id.
 */
export async function findUpload(
  file: Pick<File, "name" | "size">,
  claimedIds?: Set<string>,
): Promise<string | undefined> {
  const stem = stemOf(file.name);

  const mine = (await uploads()).data.find(
    (candidate) =>
      !claimedIds?.has(candidate.id) &&
      candidate.size_bytes === file.size &&
      stemOf(candidate.name) === stem,
  );

  if (mine && claimedIds) {
    claimedIds.add(mine.id);
  }

  return mine?.id;
}

/** stemOf drops a filename's extension. */
function stemOf(name: string): string {
  return name.replace(/\.[^.]+$/, "");
}

/**
 * startFailure is the sentence to show when a submission is refused.
 *
 * A 422 carries the message per field, and the field message is the useful
 * one: "This server cannot write avif. It can write: jpeg, png, …" tells
 * somebody what to do, where "the conversion could not be started" does not.
 * The fields are tried in the order the caller listed them, so a page names
 * its own most-likely-wrong option first.
 */
function startFailure(err: unknown, fields: string[]): string {
  if (!(err instanceof ApiError)) {
    return "The conversion could not be started.";
  }

  for (const field of ["file_id", ...fields]) {
    const message = err.first(field);

    if (message) {
      return message;
    }
  }

  return err.message;
}
