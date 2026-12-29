import { expect, mock, test } from "bun:test";
import { createElement, type FunctionComponent, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";

const page: { url: string; props: Record<string, unknown>; flash: Record<string, unknown> } = {
	url: "/account/two-factor",
	props: { auth: {}, toolGroups: [] },
	flash: {},
};

let errors: Record<string, string> = {};

mock.module("@inertiajs/react", () => ({
	usePage: () => page,
	useForm: (initial: Record<string, unknown>) =>
		new Proxy(
			{ data: initial, errors, processing: false },
			{ get: (target, key: string) => (key in target ? target[key as keyof typeof target] : () => undefined) },
		),
	router: { on: () => () => undefined },
	Head: () => null,
	Link: ({ children, href }: { children?: ReactNode; href?: string }) => createElement("a", { href }, children),
}));

const { default: TwoFactor } = await import("../../../pages/Account/TwoFactor");
const { default: Challenge } = await import("../../../pages/Auth/TwoFactorChallenge");

const off = { enabled: false, recovery_codes_left: 0, setup: null, password_required: true, verified: true };
const setup = { secret: "JBSWY3DPEHPK3PXP", uri: "otpauth://totp/Toolsusy:a@b.co?x=1", qr: "data:image/svg+xml;base64,AA==" };

const render = <P extends object>(component: FunctionComponent<P>, props?: P): string =>
	renderToStaticMarkup(createElement(component, props));

test("the second step asks for a one-time code with a numeric keyboard", () => {
	errors = {};
	const html = render(Challenge);

	expect(html).toContain('autoComplete="one-time-code"');
	expect(html).toContain('inputMode="numeric"');
	expect(html).toContain("Use a backup code instead");
	expect(html.match(/<input/g)).toHaveLength(1);
});

test("a refused code is tied to the field and announced", () => {
	errors = { code: "That code is not valid or was already used." };
	const html = render(Challenge);

	expect(html).toContain('aria-invalid="true"');
	expect(html).toContain('role="alert"');
	expect(html).toMatch(/aria-describedby="([^"]*) ?"/);
	errors = {};
});

test("turning it on asks for the password only where accounts have one", () => {
	expect(render(TwoFactor, off)).toContain('type="password"');
	expect(render(TwoFactor, { ...off, password_required: false })).not.toContain('type="password"');
});

test("an unverified account is told to verify first", () => {
	const html = render(TwoFactor, { ...off, verified: false });

	expect(html).toContain('href="/email/verify"');
	expect(html).not.toContain("<form");
});

test("setting up shows the QR code, the secret to type and a code field", () => {
	const html = render(TwoFactor, { ...off, setup });

	expect(html).toContain(`src="${setup.qr}"`);
	expect(html).toContain(setup.secret);
	expect(html).toContain('autoComplete="one-time-code"');
});

test("backup codes are shown only when the server just created them", () => {
	const on = { ...off, enabled: true, recovery_codes_left: 8 };

	expect(render(TwoFactor, on)).not.toContain("Save your backup codes");

	page.flash = { recovery_codes: ["AAAA-BBBB-CCCC-DDDD"] };
	const html = render(TwoFactor, on);

	expect(html).toContain("Save your backup codes");
	expect(html).toContain("AAAA-BBBB-CCCC-DDDD");
	expect(html).toContain("Copy all");
	expect(html).toContain("Save as text file");
	page.flash = {};
});
