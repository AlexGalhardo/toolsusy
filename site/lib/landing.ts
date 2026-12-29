/** Copy of the landing page (English only). Every claim here is backed by the catalogue or the code. */
import rootPkg from "../../package.json";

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

const screen = (src: string, alt: string) => ({ src, alt, width: 1366, height: 840 });
const releasesUrl = "https://github.com/AlexGalhardo/transylo/releases/latest";

const releaseVersion = rootPkg.version ?? "0.10.0";
const releaseTag = `v${releaseVersion}`;
const releaseSlug = releaseVersion.replaceAll(".", "-");
const releaseDownloadBase = `https://github.com/AlexGalhardo/transylo/releases/download/${releaseTag}`;

export const landing = {
	title: "Transylo: convert, compress, transcribe and edit files on your own machine",
	description:
		"An open source, self-hosted file toolbox with a native desktop app and a web app: 56 PDF, image, video, audio, transcription and developer tools, plus CLI, REST API and MCP.",
	sectionsLabel: "Sections",
	hero: {
		id: "top",
		nav: "Start",
		eyebrow: "56 tools · Native desktop & self-hosted web · Open source",
		title: "Convert, compress, transcribe and edit files on your own machine.",
		lead: "One private toolbox for PDF, image, video, audio, archives, speech transcription and developer utilities — in a native Go desktop app, a self-hosted web app, and your AI assistant.",
		download: { label: "Download", href: releasesUrl, external: true },
		docs: { label: "Read the docs", href: "/docs/getting-started/quick-start/" },
		osDownloads: [
			{
				id: "windows",
				label: "Windows",
				meta: ".exe",
				href: `${releaseDownloadBase}/transylo-${releaseSlug}-windows-amd64-setup.exe`,
				external: true,
			},
			{
				id: "macos",
				label: "macOS",
				meta: ".dmg",
				href: `${releaseDownloadBase}/transylo-${releaseSlug}-darwin-arm64.dmg`,
				external: true,
			},
			{
				id: "linux",
				label: "Linux",
				meta: ".AppImage",
				href: `${releaseDownloadBase}/transylo-${releaseSlug}-linux-amd64.AppImage`,
				external: true,
			},
		] satisfies OSDownload[],
		dockerLink: { label: "Self-host with Docker", href: "/docs/self-hosting/docker/" },
		stageTabs: [
			{
				id: "home",
				label: "Home (56)",
				image: "/screens/desktop-home.png",
				alt: "Transylo desktop Home screen listing all 56 tools with search, drag-and-drop card, and favourites",
				caption:
					"Drop any file on Home to see the tools that read it, or search all 56 image, PDF, media, archive and developer tools in one place.",
			},
			{
				id: "images",
				label: "Images",
				image: "/screens/desktop-images.png",
				alt: "Transylo Images category showing pixel art to SVG, image conversion, compression, colour vectorization with vtracer, and sprite sheet tools",
				caption:
					"Convert, compress, OCR, trace pixel art to SVG, vectorize colour photos with vtracer, and split or build sprite sheets.",
			},
			{
				id: "media",
				label: "Video & Audio",
				image: "/screens/desktop-media.png",
				alt: "Transylo Video and audio category listing video conversion, GIF, audio conversion, local speech transcription, downloader, clip and compress tools",
				caption:
					"Convert and compress video or audio, cut clips, make GIFs, download media, and transcribe speech locally.",
			},
			{
				id: "pdf",
				label: "PDF (24)",
				image: "/screens/desktop-pdf.png",
				alt: "Transylo PDF tools category listing all 24 local PDF tools",
				caption:
					"24 PDF tools — merge, split, rotate, crop, compress, OCR, protect, unlock, fill forms, sign, and Office-to-PDF — running locally.",
			},
			{
				id: "archives",
				label: "Archives",
				image: "/screens/desktop-archives.png",
				alt: "Transylo Archives category showing archive creation and safe extraction for ZIP, TAR, 7z and RAR 5",
				caption:
					"Pack ZIP, TAR, TAR.GZ and GZ archives and safely extract ZIP, TAR, 7z and RAR 5 under strict size and memory limits.",
			},
			{
				id: "download",
				label: "Downloader",
				image: "/screens/desktop-download.png",
				alt: "Transylo Download media screen for YouTube, Instagram, X and TikTok",
				caption:
					"Download video or audio from YouTube, Instagram, X and TikTok directly to your local folder with yt-dlp.",
			},
			{
				id: "dev",
				label: "Developer (17)",
				image: "/screens/desktop-dev.png",
				alt: "Transylo Developer tools category listing JSON, JSON Schema, YAML/CSV/XML conversion, diff, hashes, passwords, UUID/ULID, Base64 and JWT tools",
				caption:
					"17 instant offline utilities: JSON, YAML, CSV, XML, JSON Schema, diffs, hashes, passwords, JWTs, CPF/CNPJ and LLM cost estimation.",
			},
			{
				id: "transcribe",
				label: "Transcription",
				image: "/screens/desktop-transcribe.png",
				alt: "Transylo Transcription screen with local whisper.cpp speech model downloads and TXT/SRT/VTT output",
				caption:
					"Transcribe audio and video locally with whisper.cpp to TXT, SRT and VTT subtitles, with SHA-256 verified model downloads.",
			},
			{
				id: "history",
				label: "Queue & History",
				image: "/screens/desktop-history.png",
				alt: "Transylo Queue and history screen tracking completed conversions locally",
				caption:
					"Every batch runs in the background within your CPU core budget and stays searchable in local SQLite history.",
			},
			{
				id: "learn",
				label: "Learn",
				image: "/screens/desktop-learn.png",
				alt: "Transylo Learn screen explaining formats, engines and offline privacy",
				caption:
					"Built-in plain-language guides explaining formats, codecs, lossless vs lossy compression and local privacy.",
			},
			{
				id: "assistants",
				label: "Agents",
				image: "/screens/desktop-assistants.png",
				alt: "Transylo Agents screen generating scoped API keys and ready-to-paste MCP configs",
				caption:
					"Mint a scoped API key in one click and copy ready-to-paste MCP configs for Claude Desktop, Claude Code, Cursor or Gemini CLI.",
			},
			{
				id: "changelog",
				label: "Changelog",
				image: "/screens/desktop-changelog.png",
				alt: "Transylo Changelog screen showing recent releases and improvements inside the desktop app",
				caption:
					"Inspect release notes and newly shipped tools straight inside the app without opening a browser.",
			},
			{
				id: "licenses",
				label: "Licenses",
				image: "/screens/desktop-licenses.png",
				alt: "Transylo Open-source licenses and credits screen listing all engines, libraries and fonts",
				caption:
					"Every open-source engine, library and typeface Transylo relies on — with exact SPDX licences and direct project credits.",
			},
			{
				id: "settings",
				label: "Settings & 2FA",
				image: "/screens/desktop-settings.png",
				alt: "Transylo Settings screen with theme, language, CPU core budget, release updates, and two-factor authentication",
				caption:
					"Pick Light or Dark mode, choose English, Portuguese or Spanish, bound CPU cores, enable 2FA, and check GitHub releases.",
			},
		] satisfies StageTab[],
		licence:
			"The code is MIT. Not for commercial use: several conversion engines are GPL or AGPL.",
		licenceLink: { label: "Every engine and its licence", href: "/docs/self-hosting/licences/" },
		image: screen(
			"/screens/desktop-home.png",
			"Transylo desktop Home screen listing all 56 tools with search, drag-and-drop card, and favourites.",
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
				"/screens/desktop-pdf.png",
				"Transylo PDF tools category listing all 24 local PDF tools.",
			),
		},
		{
			id: "images",
			nav: "Images",
			eyebrow: "Images, vectors and sprites",
			title: "Convert, compress, OCR and vectorize images.",
			text: "From libvips format conversion and lossless compression to pixel-art SVG tracing, full-colour vectorization with vtracer, and Tesseract image OCR.",
			points: [
				"Convert and compress PNG, JPEG, WebP, AVIF, GIF, TIFF, BMP and SVG.",
				"Vectorize colour photos and logos to SVG with vtracer 1.1.0, or trace pixel art cleanly.",
				"Split a sprite sheet into frames and an atlas, or pack frames into one sheet.",
			],
			image: screen(
				"/screens/desktop-images.png",
				"Transylo Images category listing conversion, compression, pixel art to SVG, vtracer colour vectorization and sprite sheet tools.",
			),
		},
		{
			id: "media",
			nav: "Video & audio",
			eyebrow: "Video & audio",
			title: "Convert, cut, compress and turn clips into GIFs.",
			text: "Video and audio conversion runs on FFmpeg under resource limits, supporting modern and legacy formats alike.",
			points: [
				"Convert video between MP4, WebM, MKV and GIF with codec and resolution control.",
				"Convert audio across MP3, WAV, FLAC, Ogg, AAC, M4A, AIFF, AMR and WMA.",
				"Trim, crop or split a recording into clips, or compress large recordings cleanly.",
			],
			image: screen(
				"/screens/desktop-media.png",
				"Transylo Video and audio category listing video conversion, GIF, audio conversion, transcription, downloader, clip and compress tools.",
			),
		},
		{
			id: "transcribe",
			nav: "Transcription",
			eyebrow: "whisper.cpp · Local speech-to-text",
			title: "Transcribe audio and video completely offline.",
			text: "Download SHA-256 verified whisper.cpp speech models once with live progress and turn recordings into plain text, SRT, and WebVTT subtitles on your own CPU.",
			points: [
				"Supports MP3, WAV, FLAC, OGG, AAC, M4A, AIFF, AMR, WMA, MP4, WebM, MKV, MOV and AVI.",
				"Download tiny, base, small, medium or large-v3-turbo models directly inside the tool.",
				"Auto-detect spoken language or specify any BCP-47 tag such as en, pt-BR or es.",
			],
			image: screen(
				"/screens/desktop-transcribe.png",
				"Transylo Transcription screen with downloadable whisper.cpp speech models and TXT, SRT and VTT options.",
			),
		},
		{
			id: "download",
			nav: "Downloader",
			eyebrow: "Media downloader · yt-dlp",
			title: "Save videos and audio from YouTube, X, Instagram and TikTok.",
			text: "Paste a link, pick video or audio quality, and save directly to your local folder with zero ad-ridden websites.",
			points: [
				"Clearly marked Online so you always know which tools touch the network.",
				"Saves finished downloads straight into your local output directory and history.",
				"Works identically from the desktop app, web app, CLI and MCP server.",
			],
			image: screen(
				"/screens/desktop-download.png",
				"Transylo Download media screen saving videos and audio from YouTube, Instagram, X and TikTok.",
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
				"/screens/desktop-archives.png",
				"Transylo Archives category showing Create an archive and Extract an archive tools.",
			),
		},
		{
			id: "dev",
			nav: "Developer tools",
			eyebrow: "Developer, Brazil & LLM · 17 tools",
			title: "Instant utilities that never upload a thing.",
			text: "Run in the browser tab or natively in the desktop app. What you paste stays on your machine: nothing is sent over the network unless you run a registry lookup.",
			points: [
				"Format, validate and convert JSON, YAML, CSV and XML, and check JSON Schema.",
				"Diff text or JSON key-by-key, compute MD5/SHA/HMAC hashes, decode JWTs and encode Base64.",
				"Generate strong passwords, UUIDs/ULIDs, and validate CPF/CNPJ numbers.",
				"Count tokens, clean LLM output, convert OpenAI/Anthropic chat logs and estimate LLM cost.",
			],
			image: screen(
				"/screens/desktop-dev.png",
				"Transylo Developer tools category listing JSON, YAML, CSV, XML, JSON Schema, diff, hashes, passwords, UUID/ULID, Base64 and JWT utilities.",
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
				"/screens/desktop-history.png",
				"Transylo Queue and history screen tracking completed and failed conversions locally.",
			),
		},
		{
			id: "learn",
			nav: "Learn",
			eyebrow: "Built-in guides & changelog",
			title: "Learn which format to pick, right beside the tools.",
			text: "Plain-language reference cards explain containers, codecs, vector vs raster formats, and every engine's trade-offs — plus an in-app Changelog to see what shipped.",
			points: [
				"Zero jargon: practical guidance on WebP vs AVIF, MP4 vs WebM, PDF/A and audio bitrates.",
				"Available offline inside the desktop app in English, Portuguese and Spanish.",
				"Read full release history anytime from the built-in Changelog screen.",
			],
			image: screen(
				"/screens/desktop-learn.png",
				"Transylo Learn screen with plain-language format and privacy guides.",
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
			links: [{ label: "Full changelog", href: "/changelog" }],
			image: screen(
				"/screens/desktop-changelog.png",
				"Transylo Changelog screen displaying release history inside the desktop app.",
			),
		},
		{
			id: "assistants-screen",
			nav: "Agents",
			eyebrow: "MCP setup inside the app",
			title: "Generate a scoped API key and connect your AI agent in seconds.",
			text: "The Agents screen detects your local transylo CLI binary, mints a scoped API key, and fills ready-to-paste snippets for Claude Desktop, Claude Code, Cursor and Gemini CLI.",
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
				"/screens/desktop-assistants.png",
				"Transylo Agents screen generating scoped API keys and MCP configurations for Claude, Cursor and Gemini CLI.",
			),
		},
		{
			id: "licenses-screen",
			nav: "Licenses",
			eyebrow: "Open-source credits",
			title: "Every open-source engine, library and font credited in full.",
			text: "Transylo's own code is MIT. The built-in Licenses screen lists every open-source conversion engine, Go library, UI framework and OFL typeface with exact SPDX identifiers and project links.",
			points: [
				"Transparent copyleft notice covering FFmpeg, Ghostscript, Poppler and ClamAV.",
				"Credits Vukem, MyGo, vtracer, whisper.cpp, qpdf, libvips, Inter, Liberation Mono and Lucide Icons.",
			],
			links: [{ label: "Licences guide", href: "/docs/self-hosting/licences/" }],
			image: screen(
				"/screens/desktop-licenses.png",
				"Transylo Open-source licenses and credits screen listing all engines, libraries and fonts.",
			),
		},
		{
			id: "self-host",
			nav: "Settings & 2FA",
			eyebrow: "Native desktop · Docker · 2FA · MIT code",
			title: "Theme, language, CPU budget, updates and two-factor auth.",
			text: "The native Go desktop app runs locally on SQLite with no WebView, optional two-factor authentication, and automatic release checks. For teams, deploy the Docker image with Postgres and ClamAV.",
			points: [
				"Switch Light or Dark theme and English, Portuguese or Spanish instantaneously.",
				"Enrol TOTP two-factor authentication with a native SVG QR code and 8 recovery codes.",
				"Bound CPU cores for parallel batches and check GitHub Releases for updates.",
				"Not for commercial use: FFmpeg, Ghostscript and Poppler are GPL or AGPL, listed on /licenses.",
			],
			links: [
				{ label: "Installation", href: "/docs/getting-started/installation/" },
				{ label: "Licences", href: "/docs/self-hosting/licences/" },
			],
			image: screen(
				"/screens/desktop-settings.png",
				"Transylo Settings screen with theme, language, CPU core budget, release updates, and two-factor authentication.",
			),
		},
	] satisfies Section[],
	closing: {
		id: "start",
		nav: "Get started",
		title: "Start with one file.",
		text: "Download the native desktop app for Windows, macOS or Linux, or self-host with Docker. Free and open source on GitHub.",
		primary: { label: "Download from GitHub", href: releasesUrl, external: true },
		secondary: { label: "Quick start", href: "/docs/getting-started/quick-start/" },
		tertiary: { label: "Source code", href: "https://github.com/AlexGalhardo/transylo", external: true },
		note: "Open source under MIT. Not for commercial use: several conversion engines are GPL or AGPL.",
	},
};
