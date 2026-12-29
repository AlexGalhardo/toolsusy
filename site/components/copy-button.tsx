import { Copy } from "lucide-react";

/** Static copy button wired by Base.astro's delegated clipboard handler. */
export function CopyButton({ text, className = "" }: { text: string; className?: string }) {
	return (
		<button
			type="button"
			data-copy={text}
			aria-label="Copy code"
			className={`inline-flex size-7 items-center justify-center rounded-md text-faint transition-colors hover:bg-hover hover:text-fg ${className}`}
		>
			<Copy aria-hidden className="size-3.5" />
		</button>
	);
}
