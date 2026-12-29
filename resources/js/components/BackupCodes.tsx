import { useEffect, useRef, useState } from "react";

import { Button } from "./ui/button";

interface Props {
	codes: string[];
	onDone: () => void;
}

const fileName = "transylo-backup-codes.txt";

/** BackupCodes shows freshly created codes. The server cannot show them again. */
export default function BackupCodes({ codes, onDone }: Props): React.ReactElement {
	const [copy, setCopy] = useState<"" | "done" | "failed">("");
	const [saved, setSaved] = useState(false);
	const heading = useRef<HTMLHeadingElement>(null);
	const text = `${codes.join("\n")}\n`;

	// The codes appear after a form posts: move focus so they are not missed.
	useEffect(() => heading.current?.focus(), [codes]);

	const copyAll = async (): Promise<void> => {
		try {
			await navigator.clipboard.writeText(text);
			setCopy("done");
		} catch {
			setCopy("failed");
		}
	};

	const download = (): void => {
		const url = URL.createObjectURL(new Blob([text], { type: "text/plain" }));
		const a = document.createElement("a");
		a.href = url;
		a.download = fileName;
		a.click();
		URL.revokeObjectURL(url);
	};

	return (
		<section className="mt-6 rounded-panel border border-signal bg-raised p-5">
			<h2 ref={heading} tabIndex={-1} className="text-lg font-medium">
				Save your backup codes
			</h2>
			<p className="mt-1 text-sm text-ink-soft">
				If you lose your authenticator, each of these signs you in once. They are shown only now.
			</p>
			<ol className="tabular mt-4 grid list-inside list-decimal gap-2 rounded-field bg-sunken p-4 font-mono text-sm sm:grid-cols-2">
				{codes.map((code) => (
					<li key={code} className="select-all">
						{code}
					</li>
				))}
			</ol>
			<div className="mt-3 flex flex-wrap gap-2">
				<Button variant="outline" onClick={copyAll}>
					Copy all
				</Button>
				<Button variant="outline" onClick={download}>
					Save as text file
				</Button>
			</div>
			<p aria-live="polite" className="mt-2 min-h-5 text-sm">
				{copy === "done" && <span className="text-signal">Copied to the clipboard.</span>}
				{copy === "failed" && (
					<span className="text-bad">The browser would not let us copy. Select the codes and copy them.</span>
				)}
			</p>
			<label className="mt-2 flex items-center gap-2 text-sm">
				<input type="checkbox" checked={saved} onChange={(e) => setSaved(e.target.checked)} />I saved these codes
				somewhere safe
			</label>
			<Button className="mt-3" disabled={!saved} onClick={onDone}>
				Done
			</Button>
		</section>
	);
}
