import { type InputHTMLAttributes, useId, useState } from "react";

import Icon from "./Icon";

interface Props extends Omit<InputHTMLAttributes<HTMLInputElement>, "type" | "id"> {
  label: string;
  error?: string;
}

// PasswordField is a labelled password input with a show/hide toggle inside
// the field, on the right.
//
// The label is bound with htmlFor rather than by wrapping, because wrapping
// puts the toggle button inside the label and its text joins the input's
// accessible name: the field then announces as "Password Show password".
//
// The toggle is a real button, so it is reachable by keyboard and announced;
// aria-pressed carries its state. Revealing a password is a deliberate act, so
// it never persists: every mount starts hidden.
export default function PasswordField({ label, error, ...input }: Props) {
  const [visible, setVisible] = useState(false);
  const id = useId();
  const errorId = `${id}-error`;

  return (
    <div className="block">
      <label htmlFor={id} className="font-medium">
        {label}
      </label>
      <div className="relative mt-1">
        <input
          {...input}
          id={id}
          type={visible ? "text" : "password"}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? errorId : undefined}
          className="block w-full rounded-field border border-edge bg-raised px-3 py-2 pr-11 text-ink transition-colors duration-100 placeholder:text-ink-faint focus:border-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-signal aria-invalid:border-bad"
        />
        <button
          type="button"
          onClick={() => setVisible((v) => !v)}
          aria-label={visible ? "Hide password" : "Show password"}
          aria-pressed={visible}
          aria-controls={id}
          className="absolute inset-y-0 right-0 flex items-center rounded-r-field px-3 text-ink-faint transition-colors duration-100 hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-signal"
        >
          <Icon name={visible ? "eyeOff" : "eye"} className="size-5" />
        </button>
      </div>
      {error && (
        <p id={errorId} role="alert" className="mt-1 text-sm text-bad">
          {error}
        </p>
      )}
    </div>
  );
}
