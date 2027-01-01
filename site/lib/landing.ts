/** Copy of the landing page (English only). Every claim here is backed by the catalogue or the code. */

export type Link = { label: string; href: string; external?: boolean };

export type StageTab = {
	id: string;
	label: string;
	image: string;
	alt: string;
	caption: string;
};

export type OSDownload = {
	id: "windows" | "macos" | "linux";
	label: string;
	meta: string;
	href: string;
	external: boolean;
};

export type Section = {
	/** The anchor: /#pdf. */
	id: string;
	/** The short name in the section dots. */
	nav: string;
	eyebrow: string;
	title: string;
	text: string;
	points: string[];
	links?: Link[];
	/** A command or a short block shown under the points. */
	code?: { label: string; lines: string[] };
	image: { src: string; alt: string; width: number; height: number };
};

import { REPO_URL, installerDownloadUrls } from "./latest-release";

const screen = (src: string, alt: string) => ({ src, alt, width: 1366, height: 840 });
const releasesUrl = `${REPO_URL}/releases/latest`;
const installers = installerDownloadUrls();

export const landing = {
	title: "Toolsusy: convert, compress, edit and print files on your own machine",
	description:
		"An open source, self-hosted file toolbox with a native desktop app and a web app: 66 PDF, image, archive, productivity, network, system, API client and developer tools, plus CLI, REST API and MCP.",
	sectionsLabel: "Sections",
	hero: {
		id: "top",
		nav: "Start",
		eyebrow: "66 tools · Native desktop & self-hosted web · Open source",
		title: "Convert, compress, edit and print files on your own machine.",
		lead: "One private toolbox for PDF, image editing, archives, QR codes, Markdown notes, TodoLists, network diagnostics, system info, API client and developer utilities — in a native Go desktop app, a self-hosted web app, and your AI assistant.",
		download: { label: "Download", href: "#start", external: false },
		docs: { label: "Read the docs", href: "/docs/quick-start/" },
		osDownloads: [
			{
				id: "windows",
				label: "Windows",
				meta: ".exe",
				href: installers.windows,
				external: true,
			},
			{
				id: "macos",
				label: "macOS",
				meta: ".dmg",
				href: installers.macos,
				external: true,
			},
			{
				id: "linux",
				label: "Linux",
				meta: ".AppImage",
				href: installers.linux,
				external: true,
			},
		] satisfies OSDownload[],
		dockerLink: { label: "Self-host with Docker", href: "/docs/self-hosting/docker/" },
		stageTabs: [
			{
				id: "home",
				label: "Home (66)",
				image: "/screens/desktop-home.webp",
				alt: "Toolsusy desktop Home screen listing all 66 tools with search, drag-and-drop card, and favourites",
				caption:
					"Drop any file on Home to see the tools that read it, or search all 66 image, PDF, archive, productivity, network, system, API client and developer tools in one place.",
			},
			{
				id: "images",
				label: "Images (15)",
				image: "/screens/desktop-images.webp",
				alt: "Toolsusy Images category showing convert, compress, resize, crop, rotate, watermark, meme, blur, adjust, upscale, remove background, SVG vectorization and sprite sheet tools",
				caption:
					"15 local image tools: convert, compress, resize, crop, rotate, watermark, meme, blur, adjust, upscale, remove background, vectorize SVG, inline preview and direct print.",
			},
			{
				id: "image-editor",
				label: "Photo Editor",
				image: "/screens/desktop-image-editor.webp",
				alt: "Toolsusy pure-Go Photo editor & filters screen with uploaded and processed previews and direct Print buttons",
				caption:
					"Pure-Go image editing suite: filters, brightness, contrast, saturation, sharpen, frames, resize, crop, watermark, meme, blur, upscale and background removal — with inline preview and direct print.",
			},
			{
				id: "pdf",
				label: "PDF (24)",
				image: "/screens/desktop-pdf.webp",
				alt: "Toolsusy PDF tools category listing all 24 local PDF tools",
				caption:
					"24 PDF tools — merge, split, rotate, crop, compress, OCR, protect, unlock, fill forms, sign, Office-to-PDF, inline preview and direct print — running locally.",
			},
			{
				id: "archives",
				label: "Archives",
				image: "/screens/desktop-archives.webp",
				alt: "Toolsusy Archives category showing archive creation and safe extraction for ZIP, TAR, 7z and RAR 5",
				caption:
					"Pack ZIP, TAR, TAR.GZ and GZ archives and safely extract ZIP, TAR, 7z and RAR 5 under strict size and memory limits.",
			},
			{
				id: "dev",
				label: "Developer (25)",
				image: "/screens/desktop-dev.webp",
				alt: "Toolsusy Developer tools category listing API Client, QR Code, Markdown Notes, Wi-Fi Password, TodoList, Network Diagnostics, System Info, Regex Playground, JSON, YAML, CSV, XML, diff, hashes, passwords, UUID/ULID, Base64 and JWT tools",
				caption:
					"25 instant offline & local utilities: API Client, QR Code generator, Obsidian-style Markdown Notes, local Wi-Fi Password Viewer, Categorized TodoList, Network Diagnostics, System Info, Regex Playground (JS + Go RE2), JSON/YAML/CSV/XML, diffs, hashes, JWTs, CPF/CNPJ and LLM cost estimation.",
			},
			{
				id: "qr",
				label: "QR Code",
				image: "/screens/desktop-qr.webp",
				alt: "Toolsusy pure-Go QR Code generator screen with scannable preview, 9 export formats, HTML embed, share link and Print QR",
				caption:
					"Generate scannable QR codes offline, export to PNG, JPEG, WebP, SVG, GIF, BMP, TIFF or PDF, copy HTML embed snippets or share links, and print directly.",
			},
			{
				id: "notes",
				label: "Markdown Notes",
				image: "/screens/desktop-notes.webp",
				alt: "Toolsusy Markdown Notes screen with #tags, [[wikilinks]], split editor and live rendered visual preview",
				caption:
					"Obsidian-style local Markdown notes with #tags, [[wikilinks]], live rendered visual preview (no raw HTML) and one-click .md/.html export.",
			},
			{
				id: "todolist",
				label: "TodoList",
				image: "/screens/desktop-todolist.webp",
				alt: "Toolsusy Google Tasks-style Categorized TodoList screen with All tasks, Starred view, custom lists, due dates and collapsible Completed drawer",
				caption:
					"Google Tasks-style offline task lists with Starred view, task details, Today/Tomorrow due dates, collapsible Completed drawer and Markdown export.",
			},
			{
				id: "network",
				label: "Network",
				image: "/screens/desktop-network.webp",
				alt: "Toolsusy Network & Diagnostics screen showing live DNS records for example.com with latency",
				caption:
					"Built-in DNS lookup, Ping latency & packet loss, Traceroute hops, TCP/UDP port probe and local open-port inspector.",
			},
			{
				id: "regex",
				label: "Regex",
				image: "/screens/desktop-regex.webp",
				alt: "Toolsusy Regex Playground screen showing live Go RE2 named capture groups and replacement preview",
				caption:
					"Test regular expressions live with named capture groups, flags and replacement previews powered by linear-time Go RE2.",
			},
			{
				id: "apiclient",
				label: "API Client",
				image: "/screens/desktop-apiclient.webp",
				alt: "Toolsusy API Client workbench supporting REST, GraphQL, JSON-RPC, gRPC, WebSocket and SSE with collections and environments",
				caption:
					"Minimalist pure-Go API Client for REST, GraphQL introspection, JSON-RPC 2.0, gRPC, WebSocket and SSE with encrypted environments and cURL/Postman/OpenAPI import.",
			},
			{
				id: "history",
				label: "History",
				image: "/screens/desktop-history.webp",
				alt: "Toolsusy History screen tracking completed conversions locally",
				caption:
					"Every batch runs in the background within your CPU core budget and stays searchable in local SQLite history.",
			},
			{
				id: "learn",
				label: "Learn",
				image: "/screens/desktop-learn.webp",
				alt: "Toolsusy Learn screen explaining formats, engines and offline privacy",
				caption:
					"Built-in plain-language guides explaining formats, codecs, lossless vs lossy compression and local privacy.",
			},
			{
				id: "assistants",
				label: "Agents",
				image: "/screens/desktop-assistants.webp",
				alt: "Toolsusy Agents screen generating API keys and ready-to-paste MCP configs",
				caption:
					"Mint an API key in one click and copy ready-to-paste MCP configs for Claude Desktop, Claude Code, Cursor or Gemini CLI.",
			},
			{
				id: "changelog",
				label: "Changelog",
				image: "/screens/desktop-changelog.webp",
				alt: "Toolsusy Changelog screen showing recent releases and improvements inside the desktop app",
				caption:
					"Inspect release notes and newly shipped tools straight inside the app without opening a browser.",
			},
			{
				id: "licenses",
				label: "Licenses",
				image: "/screens/desktop-licenses.webp",
				alt: "Toolsusy Open-source licenses and credits screen listing all engines, libraries and fonts",
				caption:
					"Every open-source engine, library and typeface Toolsusy relies on — with exact SPDX licences and direct project credits.",
			},
			{
				id: "report-bug",
				label: "Report Bug",
				image: "/screens/desktop-report-bug.webp",
				alt: "Toolsusy Report Bug screen with automatic error reporting toggle, sanitized error logs and GitHub Issues link",
				caption:
					"Inspect and copy locally sanitized error logs with secrets and paths redacted, or open an issue directly on GitHub.",
			},
			{
				id: "settings",
				label: "Settings & 2FA",
				image: "/screens/desktop-settings.webp",
				alt: "Toolsusy Settings screen with theme, interface zoom (80%/100%/120%), language, CPU core budget, error reports, release updates, and two-factor authentication",
				caption:
					"Pick Light or Dark mode, adjust native interface zoom (80%, 100%, 120%), toggle fullscreen with F11, choose English, Portuguese or Spanish, bound CPU cores, manage sanitized error reports, enable 2FA, and check GitHub releases.",
			},
		] satisfies StageTab[],
		licence:
			"The code is MIT. Not for commercial use: several conversion engines are GPL or AGPL.",
		licenceLink: { label: "Every engine and its licence", href: "/docs/self-hosting/licences/" },
		image: screen(
			"/screens/desktop-home.webp",
			"Toolsusy desktop Home screen listing all 66 tools with search, drag-and-drop card, and favourites.",
		),
	},
	sections: [
		{
			id: "pdf",
			nav: "PDF",
			eyebrow: "PDF · 24 tools",
			title: "Everything you do to a PDF, in one place.",
			text: "Merge, split, rotate and crop pages. Compress, repair, protect and unlock a file. Run OCR, fill forms and sign. None of it needs an account on someone else's server.",
			points: [
				"Page tools: merge, split, extract, remove, organise, rotate and crop.",
				"Make a PDF from images, or from Word, PowerPoint and Excel files.",
				"Go the other way: PDF to JPG or PNG, to text or Markdown, or to PDF/A.",
				"Add page numbers or a watermark, compare two files, and set a password.",
			],
			links: [{ label: "PDF crop guide", href: "/docs/guide/pdf-crop/" }],
			image: screen(
				"/screens/desktop-pdf.webp",
				"Toolsusy PDF tools category listing all 24 local PDF tools.",
			),
		},
		{
			id: "images",
			nav: "Images",
			eyebrow: "Images, editing, vectors and sprites · 15 tools",
			title: "Convert, resize, crop, edit, vectorize and print images.",
			text: "Everything from libvips format conversion and lossless compression to pure-Go resize, crop, rotate, watermark, meme, blur, colour adjustments, upscaling, background removal, vtracer SVG vectorization, inline preview and direct printing.",
			points: [
				"Convert and compress PNG, JPEG, WebP, AVIF, GIF, TIFF, BMP and SVG with inline preview and print.",
				"Resize, crop, rotate/flip, watermark, create memes, blur, adjust brightness/contrast, upscale and remove flat backgrounds locally.",
				"Vectorize colour photos and logos to SVG with vtracer, trace pixel art, and split or pack sprite sheets.",
			],
			image: screen(
				"/screens/desktop-images.webp",
				"Toolsusy Images category listing conversion, editing, compression, pixel art to SVG, vtracer colour vectorization and sprite sheet tools.",
			),
		},
		{
			id: "image-editor",
			nav: "Photo Editor",
			eyebrow: "Pure-Go editing · Inline preview · Direct print",
			title: "Edit, filter, preview and print images with zero extra installs.",
			text: "All 9 editing tools run natively in pure Go with side-by-side uploaded and processed previews plus one-click system printing — no external image runtime required.",
			points: [
				"Apply colour filters, brightness, contrast, saturation, sharpening and border frames.",
				"Resize, crop to preset aspect ratios, rotate/flip, watermark, create memes, blur sensitive regions, upscale 2x–4x and remove flat backgrounds.",
				"Inspect results inline and print images or PDFs directly from the desktop app.",
			],
			image: screen(
				"/screens/desktop-image-editor.webp",
				"Toolsusy pure-Go Photo editor & filters screen with inline uploaded and processed image previews and direct Print buttons.",
			),
		},
		{
			id: "archives",
			nav: "Archives",
			eyebrow: "Safe archives",
			title: "Pack and extract ZIP, TAR, 7z and RAR 5 safely.",
			text: "Create standard archives and extract compressed packages with strict decompression-bomb, path-traversal and memory guards.",
			points: [
				"Create ZIP, TAR, TAR.GZ and GZ archives from any set of files.",
				"Extract ZIP, TAR, TAR.GZ, GZ, 7z (up to 64 MiB dictionary) and RAR 5 safely.",
				"Rejects zip-slip paths and runaway memory allocations before writing a byte.",
			],
			image: screen(
				"/screens/desktop-archives.webp",
				"Toolsusy Archives category showing Create an archive and Extract an archive tools.",
			),
		},
		{
			id: "dev",
			nav: "Developer tools",
			eyebrow: "Productivity, Network, System & Developer · 25 tools",
			title: "Instant utilities that never upload a thing.",
			text: "Run in the browser tab or natively in the desktop app. What you paste stays on your machine: nothing is sent over the network unless you run a diagnostic, registry lookup or API Client call.",
			points: [
				"Generate crisp SVG/PNG QR codes, write Obsidian-style Markdown notes with [[wikilinks]], and organize categorized TodoLists.",
				"Inspect local Wi-Fi passwords, System Information (CPU/RAM/Disks/GPU), DNS, Ping, Traceroute, TCP/UDP ports and local PIDs.",
				"Test Regex live in JS RegExp or linear-time Go RE2, send REST/GraphQL/gRPC/WS/SSE requests, and convert JSON/YAML/CSV/XML.",
				"Diff text or JSON, compute MD5/SHA/HMAC hashes, decode JWTs, validate CPF/CNPJ and estimate LLM token costs.",
			],
			image: screen(
				"/screens/desktop-dev.webp",
				"Toolsusy Developer tools category listing API Client, JSON, YAML, CSV, XML, JSON Schema, diff, hashes, passwords, UUID/ULID, Base64 and JWT utilities.",
			),
		},
		{
			id: "productivity",
			nav: "QR, Notes & Todo",
			eyebrow: "Offline productivity · Pure Go",
			title: "QR codes, Markdown notes and Google Tasks-style TodoLists on disk.",
			text: "Create scannable multi-format QR codes, take Obsidian-style Markdown notes with live rendered preview, and manage Google Tasks-style lists locally without creating another cloud account.",
			points: [
				"Pure-Go QR Code generator with scannable preview, 9 export formats (PNG/JPEG/WebP/SVG/GIF/BMP/TIFF/PDF), HTML embed, share link and Print QR.",
				"Markdown Notes with #tags, [[wikilinks]], live rendered visual preview (no raw HTML) and .md / .html export.",
				"Google Tasks-style Categorized TodoList with Starred view, details, due dates, collapsible Completed drawer and Markdown export.",
			],
			image: screen(
				"/screens/desktop-notes.webp",
				"Toolsusy Markdown Notes screen with #tags, [[wikilinks]], live rendered visual preview and export.",
			),
		},
		{
			id: "diagnostics",
			nav: "Network & Regex",
			eyebrow: "Network · System Info · Wi-Fi · Go RE2",
			title: "Diagnose networks, inspect hardware and test Regex live.",
			text: "Skip hunting for five separate CLI tools. Run DNS, Ping, Traceroute, port probes, local System Info, Wi-Fi password inspection and linear-time Go RE2 Regex testing in one window.",
			points: [
				"DNS (A/AAAA/MX/NS/TXT), Ping latency & jitter, Traceroute hops, TCP/UDP port probes and local open ports.",
				"Regex Playground with live named capture groups, flags and replacement preview.",
				"Local-only System Information reports and Wi-Fi Password Viewer with masked reveal toggles.",
			],
			image: screen(
				"/screens/desktop-network.webp",
				"Toolsusy Network & Diagnostics screen showing live DNS records for example.com with latency.",
			),
		},
		{
			id: "apiclient",
			nav: "API Client",
			eyebrow: "REST · GraphQL · JSON-RPC · gRPC · WS / SSE",
			title: "Inspect APIs without Postman bloat.",
			text: "A pure-Go 3-pane API Client workbench inside the desktop app, web app, CLI and opt-in MCP server — with encrypted environment variables and zero cloud lock-in.",
			points: [
				"Send REST, GraphQL (with __schema explorer), JSON-RPC 2.0, dynamic gRPC, WebSocket and SSE requests.",
				"Organize collections and {{var}} environments with secrets sealed at rest.",
				"Import from cURL, Postman v2.1 or OpenAPI 3.x, and run collections in CI with toolsusy collection run.",
			],
			links: [{ label: "API Client guide", href: "/docs/guide/api-client/" }],
			image: screen(
				"/screens/desktop-apiclient.webp",
				"Toolsusy API Client workbench supporting REST, GraphQL, JSON-RPC, gRPC, WebSocket and SSE.",
			),
		},
		{
			id: "history",
			nav: "History",
			eyebrow: "Queue & local history",
			title: "Track every batch in searchable SQLite history.",
			text: "Every conversion runs inside your CPU core budget, logs its exact inputs and outputs locally, and opens the output folder in one click.",
			points: [
				"Filter runs by filename, tool name, or status without leaving the app.",
				"Inspect errors with plain-English causes instead of raw subprocess dumps.",
				"Everything stays stored in your local SQLite database.",
			],
			image: screen(
				"/screens/desktop-history.webp",
				"Toolsusy Queue and history screen tracking completed and failed conversions locally.",
			),
		},
		{
			id: "learn",
			nav: "Learn",
			eyebrow: "Built-in guides & changelog",
			title: "Learn which format to pick, right beside the tools.",
			text: "Plain-language reference cards explain containers, codecs, vector vs raster formats, and every engine's trade-offs — plus an in-app Changelog to see what shipped.",
			points: [
				"Zero jargon: practical guidance on WebP vs AVIF, lossless vs lossy compression, PDF/A and EXIF privacy.",
				"Available offline inside the desktop app in English, Portuguese and Spanish.",
				"Read full release history anytime from the built-in Changelog screen.",
			],
			image: screen(
				"/screens/desktop-learn.webp",
				"Toolsusy Learn screen with plain-language format and privacy guides.",
			),
		},
		{
			id: "changelog",
			nav: "Changelog",
			eyebrow: "In-app release notes",
			title: "See every new tool and fix from inside the app.",
			text: "The Changelog screen shows what changed in every release alongside automatic GitHub update checks in Settings.",
			points: [
				"Readable release notes bundled right inside the desktop app.",
				"Pair with automatic update checks so you always know when a new release lands.",
			],
			links: [{ label: "Full changelog", href: "/changelog/" }],
			image: screen(
				"/screens/desktop-changelog.webp",
				"Toolsusy Changelog screen displaying release history inside the desktop app.",
			),
		},
		{
			id: "assistants-screen",
			nav: "In-app agents",
			eyebrow: "MCP setup inside the app",
			title: "Generate an API key and connect your AI agent in seconds.",
			text: "The Agents screen detects your local toolsusy CLI binary, mints an API key, and fills ready-to-paste snippets for Claude Desktop, Claude Code, Cursor and Gemini CLI.",
			points: [
				"One-click API key generation — shown once, never written to preferences.",
				"Tabbed configs tailored for Claude Desktop, Claude Code, Cursor and Gemini CLI.",
				"Every pipeline tool shares the exact same schema across UI, CLI, REST API and MCP.",
			],
			links: [
				{ label: "MCP guide", href: "/docs/mcp/overview/" },
				{ label: "REST API", href: "/docs/api/overview/" },
			],
			image: screen(
				"/screens/desktop-assistants.webp",
				"Toolsusy Agents screen generating API keys and MCP configurations for Claude, Cursor and Gemini CLI.",
			),
		},
		{
			id: "licenses-screen",
			nav: "Licenses",
			eyebrow: "Open-source credits",
			title: "Every open-source engine, library and font credited in full.",
			text: "Toolsusy's own code is MIT. The built-in Licenses screen lists every open-source conversion engine, Go library, UI framework and OFL typeface with exact SPDX identifiers and project links.",
			points: [
				"Transparent copyleft notice covering Ghostscript, Poppler and ClamAV.",
				"Credits Vukem, MyGo, vtracer, qpdf, libvips, Inter, Liberation Mono and Lucide Icons.",
			],
			links: [{ label: "Licences guide", href: "/docs/self-hosting/licences/" }],
			image: screen(
				"/screens/desktop-licenses.webp",
				"Toolsusy Open-source licenses and credits screen listing all engines, libraries and fonts.",
			),
		},
		{
			id: "report-bug",
			nav: "Report Bug",
			eyebrow: "Sanitized diagnostics · GitHub Issues",
			title: "Redacted local error logs ready to share safely.",
			text: "Unexpected failures are recorded locally with secrets, API keys, tokens, emails, IPs and user paths automatically redacted — nothing leaves your computer until you copy or open an issue.",
			points: [
				"Toggle local sanitized error capture on or off anytime from Report Bug.",
				"Copy combined diagnostic logs in one click or open a prefilled GitHub Issue.",
				"Optional fine-grained GitHub token stored only in a local 0600 credential file.",
			],
			image: screen(
				"/screens/desktop-report-bug.webp",
				"Toolsusy Report Bug screen with automatic error reporting toggle, sanitized error logs and GitHub Issues link.",
			),
		},
		{
			id: "self-host",
			nav: "Settings & 2FA",
			eyebrow: "Native desktop · Docker · 2FA · MIT code",
			title: "Theme, zoom, language, CPU budget, error reports and 2FA.",
			text: "The native Go desktop app runs locally on SQLite with no WebView, native 80%/100%/120% zoom, F11 fullscreen, sanitized error reports, optional two-factor authentication, and automatic release checks. For teams, deploy the Docker image with Postgres and ClamAV.",
			points: [
				"Switch Light or Dark theme, scale the interface (80%, 100%, 120%), toggle fullscreen with F11, and pick English, Portuguese or Spanish.",
				"Enrol TOTP two-factor authentication with a native SVG QR code and 8 recovery codes.",
				"Bound CPU cores for parallel batches and check GitHub Releases for updates.",
				"Not for commercial use: Ghostscript, Poppler and ClamAV are GPL or AGPL, listed on /licenses.",
			],
			links: [
				{ label: "Installation", href: "/docs/installation/" },
				{ label: "Licences", href: "/docs/self-hosting/licences/" },
			],
			image: screen(
				"/screens/desktop-settings.webp",
				"Toolsusy Settings screen with theme, language, CPU core budget, release updates, and two-factor authentication.",
			),
		},
	] satisfies Section[],
	closing: {
		id: "start",
		nav: "Get started",
		title: "Start with one file.",
		text: "Download the native desktop app for Windows, macOS or Linux, or self-host with Docker. Free and open source on GitHub.",
		primary: { label: "Download from GitHub", href: releasesUrl, external: true },
		secondary: { label: "Quick start", href: "/docs/quick-start/" },
		tertiary: { label: "Source code", href: "https://github.com/AlexGalhardo/toolsusy", external: true },
		note: "Open source under MIT. Not for commercial use: several conversion engines are GPL or AGPL.",
	},
};
