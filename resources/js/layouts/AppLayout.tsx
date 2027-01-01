import { Link, usePage } from "@inertiajs/react";
import type { ReactNode } from "react";

import Icon from "../components/Icon";
import ReleaseLabel from "../components/ReleaseLabel";
import Sidebar from "../components/Sidebar";
import { buildToastIssueUrl } from "../lib/errorReports";
import type { SharedProps } from "../types";

/**
 * The shell every page sits in: a navigation column on the left and the page
 * on the right. The column is its own component because it is a fixed panel on
 * a wide screen and a drawer behind a hamburger on a phone; the footer holds
 * the one thing a visitor legally needs to find, which is the licence notice.
 * The release sits fixed in the bottom-right corner of every page, and the
 * footer leaves room so the last line is never under it.
 */
export default function AppLayout({ children }: { children: ReactNode }): React.ReactElement {
  const page = usePage<SharedProps>();
  const { auth } = page.props;
  const message = page.flash?.success ?? page.flash?.status;
  const flashError = typeof page.flash?.error === "string" ? page.flash.error : null;
  const flashWarning = typeof page.flash?.warning === "string" ? page.flash.warning : null;
  const currentPath = typeof window !== "undefined" ? window.location.pathname : "/";

  return (
    <div className="min-h-dvh md:pl-64">
      {/* Keyboard users reach the content without walking the header. */}
      <a
        href="#main"
        className="sr-only focus-visible:not-sr-only focus-visible:absolute focus-visible:left-4 focus-visible:top-4 focus-visible:z-50 focus-visible:rounded-field focus-visible:bg-raised focus-visible:px-3 focus-visible:py-2 focus-visible:shadow-lifted"
      >
        Skip to content
      </a>

      <Sidebar />
      <ReleaseLabel />

      <div className="flex min-h-dvh flex-col md:min-h-dvh">
      <main id="main" className="edge-safe mx-auto w-full max-w-5xl flex-1 py-10">
        {typeof message === "string" && (
          <p
            role="status"
            className="mb-8 flex items-start gap-2 rounded-panel border border-ok/30 bg-ok-soft px-4 py-3 text-sm text-ink"
          >
            <Icon name="check" className="mt-0.5 size-4 shrink-0 text-ok" />
            <span>{message}</span>
          </p>
        )}
        {flashError && (
          <div
            role="alert"
            className="mb-8 flex items-center justify-between gap-3 rounded-panel border border-bad/30 bg-bad-soft px-4 py-3 text-sm text-bad"
          >
            <span className="min-w-0 flex-1">{flashError}</span>
            <a
              href={buildToastIssueUrl("error", flashError, currentPath)}
              target="_blank"
              rel="noopener noreferrer"
              className="shrink-0 rounded-field border border-bad/30 px-2.5 py-1 text-xs font-semibold hover:underline"
            >
              Report
            </a>
          </div>
        )}
        {flashWarning && (
          <div
            role="status"
            className="mb-8 flex items-center justify-between gap-3 rounded-panel border border-warn/30 bg-warn-soft px-4 py-3 text-sm text-warn"
          >
            <span className="min-w-0 flex-1">{flashWarning}</span>
            <a
              href={buildToastIssueUrl("warn", flashWarning, currentPath)}
              target="_blank"
              rel="noopener noreferrer"
              className="shrink-0 rounded-field border border-warn/30 px-2.5 py-1 text-xs font-semibold hover:underline"
            >
              Report
            </a>
          </div>
        )}
        {children}
      </main>

      <footer className="border-t border-edge pb-8">
        <div className="edge-safe mx-auto flex max-w-5xl flex-col gap-3 py-6 text-sm text-ink-soft sm:flex-row sm:items-center sm:justify-between">
          <p>
            Open source, self-hosted, MIT.{" "}
            <Link href="/licenses" className="text-signal hover:underline">
              Every engine&rsquo;s licence
            </Link>{" "}
            is declared &mdash; some are copyleft.
          </p>
          <a
            href="https://github.com/AlexGalhardo/toolsusy"
            className="flex items-center gap-1.5 text-signal hover:underline"
          >
            Source
            <Icon name="external" className="size-3.5" />
          </a>
        </div>
      </footer>
      </div>
    </div>
  );
}
