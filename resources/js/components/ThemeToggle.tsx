import { useEffect, useState } from "react";

import Icon from "./Icon";
import { apply, read, resolve, watchSystem, type Choice } from "../lib/theme";

/**
 * ThemeToggle matches DoClip's single-row sidebar toggle button:
 * shows a sun icon + "Light theme" while dark mode is active, and a moon icon
 * + "Dark theme" while light mode is active.
 */
export default function ThemeToggle(): React.ReactElement {
  const [choice, setChoice] = useState<Choice | null>(null);
  const [dark, setDark] = useState<boolean>(true);

  useEffect(() => {
    const stored = read();
    setChoice(stored);
    setDark(resolve(stored));
  }, []);

  useEffect(() => {
    if (choice !== "system") {
      return;
    }

    return watchSystem(() => {
      const next = resolve("system");
      document.documentElement.classList.toggle("dark", next);
      setDark(next);
    });
  }, [choice]);

  function toggle(): void {
    const nextDark = !dark;
    setChoice(apply(nextDark ? "dark" : "light"));
    setDark(nextDark);
  }

  const label = dark ? "Light theme" : "Dark theme";

  return (
    <button
      type="button"
      onClick={toggle}
      title={label}
      aria-label={label}
      className="flex min-h-11 w-full cursor-pointer items-center gap-3 rounded-field px-3 text-sm text-ink-soft transition-colors duration-100 hover:bg-sunken hover:text-ink md:min-h-9"
    >
      <Icon name={dark ? "sun" : "moon"} className="size-4 shrink-0" />
      <span className="truncate">{label}</span>
    </button>
  );
}
