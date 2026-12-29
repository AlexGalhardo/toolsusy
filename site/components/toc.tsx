import { ui as t } from "@/lib/ui-text";
import type { Heading } from "@/lib/toc";

/** "On this page" (or another label); Base.astro wires the scroll-spy over `nav[data-toc] a`. */
export function Toc({ headings, label }: { headings: Heading[]; label?: string }) {
	label ??= t.onThisPage;

	if (headings.length === 0) return null;

	return (
		<nav aria-label={label} data-toc className="text-sm">
			<p className="mb-3 text-xs font-semibold tracking-wide text-fg">{label}</p>
			<ul className="space-y-1 border-l border-border">
				{headings.map((h) => (
					<li key={h.id}>
						<a
							href={`#${h.id}`}
							className={`-ml-px block border-l border-transparent py-1 leading-snug text-muted transition-colors hover:text-fg ${h.depth === 3 ? "pl-6" : "pl-3"}`}
						>
							{h.text}
						</a>
					</li>
				))}
			</ul>
		</nav>
	);
}
