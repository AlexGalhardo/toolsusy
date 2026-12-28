/** The site is served from `origin + base`. https://alexgalhardo.github.io/transylo uses a base of `/transylo`. */
const base = import.meta.env.BASE_URL.replace(/\/$/, "");

export const site = {
	name: "Transylo",
	origin: import.meta.env.SITE as string,
	base,
	url: `${import.meta.env.SITE}${base}`,
	repo: "https://github.com/AlexGalhardo/transylo",
	releases: "https://github.com/AlexGalhardo/transylo/releases",
	editBase: "https://github.com/AlexGalhardo/transylo/edit/main/site/content",
} as const;

/** Prefixes an internal path (`/docs/...`, `/icon.svg`) with the base path; anything else is returned as is. */
export function withBase(href: string): string {
	if (!href.startsWith("/") || href.startsWith("//") || base === "") return href;
	return `${base}${href}`;
}
