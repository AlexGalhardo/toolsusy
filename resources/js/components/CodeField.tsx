import { type InputHTMLAttributes, type Ref, useId } from "react";

interface Props extends Omit<InputHTMLAttributes<HTMLInputElement>, "id"> {
	label: string;
	hint?: string;
	error?: string;
	/** "app" is the 6-digit code of an authenticator, "backup" a saved backup code. */
	kind: "app" | "backup" | "either";
	ref?: Ref<HTMLInputElement>;
}

const kinds: Record<Props["kind"], InputHTMLAttributes<HTMLInputElement>> = {
	// One input, not six boxes: autofill and paste work, and a screen reader
	// reads one field.
	app: { autoComplete: "one-time-code", inputMode: "numeric", maxLength: 7, spellCheck: false },
	backup: { autoComplete: "off", inputMode: "text", maxLength: 24, spellCheck: false, autoCapitalize: "characters" },
	either: { autoComplete: "one-time-code", inputMode: "text", maxLength: 24, spellCheck: false },
};

/** CodeField is a labelled code input whose error is tied to it and announced. */
export default function CodeField({ label, hint, error, kind, ...input }: Props): React.ReactElement {
	const id = useId();
	const hintId = `${id}-hint`;
	const errorId = `${id}-error`;
	const described = [hint ? hintId : "", error ? errorId : ""].filter(Boolean).join(" ");

	return (
		<div>
			<label htmlFor={id} className="font-medium">
				{label}
			</label>
			{hint && (
				<p id={hintId} className="text-sm text-ink-soft">
					{hint}
				</p>
			)}
			<input
				{...kinds[kind]}
				{...input}
				id={id}
				type="text"
				aria-invalid={error ? true : undefined}
				aria-describedby={described || undefined}
				className="tabular mt-1 block w-full rounded-field border border-edge bg-sunken px-3 py-2 font-mono text-lg tracking-widest aria-invalid:border-bad"
			/>
			{error && (
				<p id={errorId} role="alert" className="mt-1 text-sm text-bad">
					{error}
				</p>
			)}
		</div>
	);
}
