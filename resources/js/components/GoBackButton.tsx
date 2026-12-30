import { router } from "@inertiajs/react";
import { useEffect, useState } from "react";

import Icon from "./Icon";

const trail: string[] = [];
let listenerAttached = false;

function ensureTrailTracking(): void {
  if (listenerAttached || typeof window === "undefined") {
    return;
  }

  listenerAttached = true;
  const initial = window.location.pathname + window.location.search;
  if (trail.length === 0) {
    trail.push(initial);
  }

  router.on("navigate", (event) => {
    const next = event.detail.page.url;
    if (trail[trail.length - 1] !== next) {
      trail.push(next);
      if (trail.length > 50) {
        trail.shift();
      }
    }
  });
}

/**
 * GoBackButton renders a compact back button placed on the left of page titles.
 * Uses the in-app Inertia history stack (falling back to browser history or /).
 */
export default function GoBackButton(): React.ReactElement {
  const [canGoBack, setCanGoBack] = useState(false);

  useEffect(() => {
    ensureTrailTracking();
    const update = () => {
      setCanGoBack(trail.length > 1 || window.history.length > 1);
    };
    update();

    return router.on("navigate", update);
  }, []);

  function goBack(): void {
    if (trail.length > 1) {
      trail.pop();
      const target = trail[trail.length - 1];
      if (target) {
        router.visit(target);
        return;
      }
    }

    if (typeof window !== "undefined" && window.history.length > 1) {
      window.history.back();
      return;
    }

    router.visit("/");
  }

  return (
    <button
      type="button"
      onClick={goBack}
      disabled={!canGoBack}
      aria-label="Go back"
      title="Go back"
      className="mt-0.5 flex size-9 shrink-0 cursor-pointer items-center justify-center rounded-field border border-edge bg-raised text-ink-soft transition-colors duration-100 hover:bg-sunken hover:text-ink disabled:cursor-not-allowed disabled:opacity-40"
    >
      <Icon name="arrowLeft" className="size-4" />
    </button>
  );
}
