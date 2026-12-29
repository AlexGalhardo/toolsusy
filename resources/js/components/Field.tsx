import { type InputHTMLAttributes, useId } from "react";

interface Props extends InputHTMLAttributes<HTMLInputElement> {
  label: string;
  error?: string;
}

// Field is a labelled input whose validation error is linked by ARIA and
// announced.
export default function Field({
  label,
  error,
  id: providedId,
  "aria-describedby": describedBy,
  ...input
}: Props) {
  const generatedId = useId();
  const id = providedId ?? generatedId;
  const errorId = `${id}-error`;
  const described = [describedBy, error ? errorId : ""].filter(Boolean).join(" ");

  return (
    <div className="block">
      <label htmlFor={id} className="font-medium">
        {label}
      </label>
      <input
        {...input}
        id={id}
        aria-invalid={Boolean(error) || undefined}
        aria-describedby={described || undefined}
        className="mt-1 block w-full rounded-field border border-edge bg-raised px-3 py-2 text-ink transition-colors duration-100 placeholder:text-ink-faint focus:border-signal focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-signal aria-invalid:border-bad"
      />
      {error && (
        <p id={errorId} role="alert" className="mt-1 text-sm text-bad">
          {error}
        </p>
      )}
    </div>
  );
}
