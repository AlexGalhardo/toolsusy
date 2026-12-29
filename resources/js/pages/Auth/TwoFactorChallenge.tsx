import { Head, Link, useForm } from "@inertiajs/react";
import { type FormEvent, useEffect, useRef, useState } from "react";

import CodeField from "../../components/CodeField";
import { authSubmitClass } from "./submitClass";

/** The second step of a sign-in: an app code, or a saved backup code. */
export default function TwoFactorChallenge(): React.ReactElement {
	const [backup, setBackup] = useState(false);
	const form = useForm({ code: "", recovery_code: "" });
	const input = useRef<HTMLInputElement>(null);
	const field = backup ? "recovery_code" : "code";

	useEffect(() => input.current?.focus(), [backup]);

	const submit = (e: FormEvent) => {
		e.preventDefault();
		// So the same message is announced again on the next failure.
		form.clearErrors();
		form.post("/two-factor-challenge", {
			onError: () => input.current?.focus(),
			onFinish: () => form.reset(),
		});
	};

	const toggle = (): void => {
		form.reset();
		form.clearErrors();
		setBackup(!backup);
	};

	return (
		<div className="max-w-sm">
			<Head title={backup ? "Use a backup code" : "Enter your code"} />
			<h1 className="mb-2 text-2xl font-semibold">{backup ? "Use a backup code" : "Enter your code"}</h1>
			<p className="mb-4 text-ink-soft">
				{backup
					? "Type one of the codes you saved when you turned on two-factor authentication. Each code works once."
					: "Open your authenticator app and type the 6-digit code for Transylo."}
			</p>
			<form onSubmit={submit} className="space-y-4">
				<CodeField
					key={field}
					ref={input}
					kind={backup ? "backup" : "app"}
					label={backup ? "Backup code" : "Authentication code"}
					name={field}
					required
					value={form.data[field]}
					onChange={(e) => form.setData(field, e.target.value)}
					error={form.errors[field]}
				/>
				<button type="submit" disabled={form.processing} className={`w-full ${authSubmitClass}`}>
					{backup ? "Sign in with this code" : "Verify"}
				</button>
			</form>
			<p className="mt-6 flex flex-wrap gap-4 text-sm">
				<button type="button" onClick={toggle} className="text-signal hover:underline">
					{backup ? "Use the authenticator app instead" : "Use a backup code instead"}
				</button>
				<Link href="/login" className="text-ink-soft hover:underline">
					Back to sign in
				</Link>
			</p>
		</div>
	);
}
