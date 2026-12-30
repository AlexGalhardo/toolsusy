import { Head, Link, usePage } from "@inertiajs/react";

import ErrorReportsCard from "../components/ErrorReportsCard";
import GoBackButton from "../components/GoBackButton";
import Icon from "../components/Icon";
import type { SharedProps } from "../types";

interface Props {
  issuesUrl?: string;
}

const defaultIssuesURL = "https://github.com/AlexGalhardo/toolsusy/issues";

export default function ReportBug({ issuesUrl = defaultIssuesURL }: Props): React.ReactElement {
  const { auth } = usePage<SharedProps>().props;
  const signedIn = Boolean(auth?.user);

  return (
    <>
      <Head title="Report Bug" />

      <div className="max-w-3xl">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="flex items-start gap-3">
            <GoBackButton />
            <div>
              <h1 className="text-3xl font-semibold tracking-tight">Report Bug</h1>
              <p className="mt-2 text-ink-soft">
                Inspect and copy sanitized error logs, configure automatic error reports, or open an
                issue directly on GitHub.
              </p>
            </div>
          </div>

          <a
            href={issuesUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex min-h-10 items-center gap-2 rounded-field bg-signal px-4 py-2 text-sm font-medium text-raised transition-opacity duration-100 hover:opacity-90 dark:text-surface"
          >
            <Icon name="bug" className="size-4" />
            Open GitHub Issues
            <Icon name="external" className="size-3.5" />
          </a>
        </div>

        {signedIn ? (
          <ErrorReportsCard />
        ) : (
          <section className="mt-8 rounded-panel border border-edge bg-raised p-5">
            <h2 className="text-lg font-medium">Automatic error reports &amp; logs</h2>
            <p className="mt-2 text-sm text-ink-soft">
              Sign in to view recent sanitized error logs, copy diagnostic reports, or configure a
              GitHub token for automatic reporting. You can also report any bug directly in{" "}
              <a
                href={issuesUrl}
                target="_blank"
                rel="noopener noreferrer"
                className="text-signal hover:underline"
              >
                GitHub Issues
              </a>
              .
            </p>
            <Link
              href="/login"
              className="mt-4 inline-flex min-h-10 items-center rounded-field border border-edge bg-surface px-4 text-sm font-medium text-ink transition-colors duration-100 hover:bg-sunken"
            >
              Log in
            </Link>
          </section>
        )}
      </div>
    </>
  );
}
