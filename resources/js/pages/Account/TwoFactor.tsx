import { Head, Link, useForm, usePage } from "@inertiajs/react";
import { type FormEvent, useEffect, useRef, useState } from "react";

import BackupCodes from "../../components/BackupCodes";
import CodeField from "../../components/CodeField";
import PasswordField from "../../components/PasswordField";
import { Button } from "../../components/ui/button";

interface Setup {
	secret: string;
	uri: string;
	// An SVG data: URL drawn by the server.
	qr: string;
}

interface Props {
	enabled: boolean;
	recovery_codes_left: number;
	setup: Setup | null;
	// False where PASSWORD_AUTH is off: nobody there has a password.
	password_required: boolean;
	verified: boolean;
}

const path = "/account/two-factor";

/** Two-factor settings: turn it on, replace the backup codes, turn it off. */
export default function TwoFactor({
	enabled,
	recovery_codes_left: left,
	setup,
	password_required: passwordRequired,
	verified,
}: Props): React.ReactElement {
	// Flashed, so the back button cannot bring the codes back. Kept in state so
	// a later form error does not take them off the screen before they are saved.
	const flashed = usePage().flash?.recovery_codes as string[] | undefined;
	const [codes, setCodes] = useState<string[] | undefined>(flashed);

	useEffect(() => {
		if (flashed) setCodes(flashed);
	}, [flashed]);

	return (
		<>
			<Head title="Two-factor authentication" />
			<div className="max-w-[70ch]">
				<p className="text-sm">
					<Link href="/account" className="text-signal hover:underline">
						Back to your account
					</Link>
				</p>
				<h1 className="mt-2 text-3xl font-semibold tracking-tight">Two-factor authentication</h1>
				<p className="mt-2 text-ink-soft">
					{enabled
						? `On. Signing in asks for a code from your authenticator app. ${left} backup ${left === 1 ? "code" : "codes"} left.`
						: "Off. Turn it on to ask for a code from an authenticator app after your password or Google sign-in."}
				</p>

				{codes && <BackupCodes codes={codes} onDone={() => setCodes(undefined)} />}

				{enabled ? (
					<>
						<ProofForm
							title="New backup codes"
							description="The ones you have now stop working."
							action="Create new codes"
							url={`${path}/recovery-codes`}
							passwordRequired={passwordRequired}
						/>
						<ProofForm
							title="Turn off"
							description="Signing in will ask for your password only. Every other session is signed out."
							action="Turn off two-factor authentication"
							url={`${path}/disable`}
							passwordRequired={passwordRequired}
						/>
						<p className="mt-4 text-sm text-ink-soft">API keys you already created keep working.</p>
					</>
				) : !verified ? (
					<p className="mt-6">
						<Link href="/email/verify" className="text-signal hover:underline">
							Verify your email address
						</Link>{" "}
						before turning it on.
					</p>
				) : setup ? (
					<Enrol setup={setup} />
				) : (
					<Start passwordRequired={passwordRequired} />
				)}
			</div>
		</>
	);
}

function Panel({ title, children }: { title: string; children: React.ReactNode }): React.ReactElement {
	return (
		<section className="mt-6 rounded-panel border border-edge bg-raised p-5">
			<h2 className="text-lg font-medium">{title}</h2>
			<div className="mt-2 space-y-4">{children}</div>
		</section>
	);
}

function Start({ passwordRequired }: { passwordRequired: boolean }): React.ReactElement {
	const form = useForm({ password: "" });

	return (
		<Panel title="Turn on">
			<p className="text-sm text-ink-soft">
				You need an authenticator app on your phone or computer, any that supports one-time codes.
			</p>
			<form
				onSubmit={(e: FormEvent) => {
					e.preventDefault();
					form.clearErrors();
					form.post(path, { preserveScroll: true, onFinish: () => form.reset() });
				}}
				className="space-y-4"
			>
				{passwordRequired && (
					<>
						<PasswordField
							label="Current password"
							autoComplete="current-password"
							required
							value={form.data.password}
							onChange={(e) => form.setData("password", e.target.value)}
							error={form.errors.password}
						/>
						<p className="text-sm text-ink-soft">
							Signed up with Google and never chose a password? Sign out and use “Forgot your
							password?” to set one.
						</p>
					</>
				)}
				{!passwordRequired && form.errors.password && (
					<p role="alert" className="text-sm text-bad">
						{form.errors.password}
					</p>
				)}
				<Button type="submit" disabled={form.processing}>
					Turn on two-factor authentication
				</Button>
			</form>
		</Panel>
	);
}

function Enrol({ setup }: { setup: Setup }): React.ReactElement {
	const form = useForm({ code: "" });
	const input = useRef<HTMLInputElement>(null);
	const [copied, setCopied] = useState("");

	const copy = async (): Promise<void> => {
		try {
			await navigator.clipboard.writeText(setup.secret);
			setCopied("Copied to the clipboard.");
		} catch {
			setCopied("The browser would not let us copy. Select the key and copy it.");
		}
	};

	return (
		<Panel title="Add Toolsusy to your authenticator">
			<p className="text-sm text-ink-soft">1. Scan this code with the app.</p>
			{/* White behind it: scanners need the contrast in the dark theme too. */}
			<img
				src={setup.qr}
				alt="QR code to scan with your authenticator app. The key below does the same."
				width={220}
				height={220}
				className="rounded-field bg-white p-2"
			/>
			<div>
				<label className="block text-sm text-ink-soft">
					Or type this key into the app
					<input
						readOnly
						value={setup.secret}
						onFocus={(e) => e.currentTarget.select()}
						className="tabular mt-1 block w-full rounded-field border border-edge bg-sunken px-3 py-2 font-mono text-ink"
					/>
				</label>
				<div className="mt-2 flex flex-wrap items-center gap-3 text-sm">
					<Button variant="outline" onClick={copy}>
						Copy key
					</Button>
					<a href={setup.uri} className="text-signal hover:underline">
						Open in an app on this device
					</a>
				</div>
				<p aria-live="polite" className="mt-1 min-h-5 text-sm">
					{copied}
				</p>
			</div>
			<form
				onSubmit={(e: FormEvent) => {
					e.preventDefault();
					form.clearErrors();
					form.post(`${path}/confirm`, { onError: () => input.current?.focus() });
				}}
				className="space-y-4"
			>
				<CodeField
					ref={input}
					kind="app"
					label="2. Enter the 6-digit code the app shows"
					required
					value={form.data.code}
					onChange={(e) => form.setData("code", e.target.value)}
					error={form.errors.code}
				/>
				<Button type="submit" disabled={form.processing}>
					Confirm and turn on
				</Button>
			</form>
		</Panel>
	);
}

function ProofForm({
	title,
	description,
	action,
	url,
	passwordRequired,
}: {
	title: string;
	description: string;
	action: string;
	url: string;
	passwordRequired: boolean;
}): React.ReactElement {
	const form = useForm({ password: "", code: "" });
	const input = useRef<HTMLInputElement>(null);

	return (
		<Panel title={title}>
			<p className="text-sm text-ink-soft">{description}</p>
			<form
				onSubmit={(e: FormEvent) => {
					e.preventDefault();
					form.clearErrors();
					form.post(url, {
						preserveScroll: true,
						onError: () => input.current?.focus(),
						onSuccess: () => form.reset(),
					});
				}}
				className="space-y-4"
			>
				{passwordRequired && (
					<PasswordField
						label="Current password"
						autoComplete="current-password"
						required
						value={form.data.password}
						onChange={(e) => form.setData("password", e.target.value)}
						error={form.errors.password}
					/>
				)}
				<CodeField
					ref={input}
					kind="either"
					label="Authentication or backup code"
					required
					value={form.data.code}
					onChange={(e) => form.setData("code", e.target.value)}
					error={form.errors.code}
				/>
				<Button type="submit" variant="outline" disabled={form.processing}>
					{action}
				</Button>
			</form>
		</Panel>
	);
}
