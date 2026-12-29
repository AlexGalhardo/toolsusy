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
	id: "windows" | "macos" | "linux" | "docker";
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
			{ id: "windows", label: "Windows", meta: ".exe / .zip", href: releasesUrl, external: true },
			{ id: "macos", label: "macOS", meta: ".dmg", href: releasesUrl, external: true },
			{ id: "linux", label: "Linux", meta: ".AppImage", href: releasesUrl, external: true },
			{ id: "docker", label: "Self-host", meta: "Docker", href: "/docs/self-hosting/docker/", external: false },
		] satisfies OSDownload[],
		stageTabs: [
			{
				id: "home",
				label: "56 Tools",
				image: "/screens/desktop-home.png",
				alt: "Transylo desktop Home screen listing 56 tools with search, drag-and-drop card, and favourites",
				caption:
					"Drop any file on Home to see the tools that read it, or search all 56 image, PDF, media, archive and developer tools in one place.",
			},
			{
				id: "pdf",
				label: "PDF Workbench",
				image: "/screens/desktop-pdf.png",
				alt: "Transylo Merge PDFs workbench combining local PDF documents with qpdf",
				caption:
					"24 PDF tools — merge, split, rotate, crop, compress, OCR, protect, unlock, fill forms, sign, and Office-to-PDF — running locally.",
			},
			{
				id: "images",
				label: "Images & SVG",
				image: "/screens/desktop-images.png",
				alt: "Transylo Pixel art to SVG conversion workbench with results and CPU core meter",
				caption:
					"Convert, compress, OCR, trace pixel art to SVG, vectorize colour photos with vtracer, and split or build sprite sheets.",
			},
			{
				id: "data",
				label: "JSON & Data",
				image: "/screens/desktop-data.png",
				alt: "Transylo Format, validate and convert data screen for JSON, YAML, CSV and XML",
				caption:
					"17 instant offline utilities: JSON, YAML, CSV, XML, JSON Schema, diffs, hashes, passwords, JWTs, CPF/CNPJ and LLM cost estimation.",
			},
			{
				id: "history",
				label: "Queue & History",
				image: "/screens/desktop-history.png",
				alt: "Transylo Queue and history screen listing completed conversions locally",
				caption:
					"Every batch runs in the background within your CPU core budget and stays searchable in your local SQLite history.",
			},
			{
				id: "settings",
				label: "Security & Controls",
				image: "/screens/desktop-settings.png",
				alt: "Transylo Settings screen with theme, language, CPU core budget, updates, and two-factor authentication",
				caption:
					"Pick Light or Dark mode, choose English, Portuguese or Spanish, bound CPU cores, enable 2FA, and check GitHub releases.",
			},
		] satisfies StageTab[],
		licence:
			"The code is MIT. Not for commercial use: several conversion engines are GPL or AGPL.",
		licenceLink: { label: "Every engine and its licence", href: "/docs/self-hosting/licences/" },
		image: screen(
			"/screens/desktop-home.png",
			"Transylo desktop Home screen listing 56 tools with search, drag-and-drop card, and favourites.",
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
				"Transylo Merge PDFs workbench combining local PDF documents with qpdf.",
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
				"Vectorize colour photos and logos to SVG with vtracer, or trace pixel art cleanly.",
				"Split a sprite sheet into frames and an atlas, or pack frames into one sheet.",
				"Pack ZIP, TAR.GZ, TAR and GZ archives, and extract ZIP, TAR, 7z and RAR 5.",
			],
			image: screen(
				"/screens/desktop-images.png",
				"Transylo Pixel art to SVG workbench showing finished results and CPU core budget.",
			),
		},
		{
			id: "media",
			nav: "Video & audio",
			eyebrow: "Video, audio and transcription",
			title: "Convert, cut, download and transcribe locally.",
			text: "Video and audio conversion runs on FFmpeg under resource limits, and local speech-to-text runs on whisper.cpp with downloadable, SHA-256 verified models.",
			points: [
				"Convert video between MP4, WebM, MKV and GIF, and audio from MP3, WAV, FLAC, Ogg, AAC, M4A, AIFF, AMR and WMA.",
				"Transcribe audio and video locally to TXT, SRT and VTT subtitles with whisper.cpp.",
				"Cut, crop or split a recording into clips, compress a file, or make a GIF.",
				"Download from YouTube, Instagram, X or TikTok as video or audio.",
			],
			image: screen(
				"/screens/desktop-history.png",
				"Transylo Queue and history screen tracking completed conversions locally.",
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
				"/screens/desktop-diff.png",
				"Transylo Diff JSON and text screen highlighting added and removed lines locally.",
			),
		},
		{
			id: "agents",
			nav: "Agents",
			eyebrow: "CLI · REST API · MCP",
			title: "Your AI assistant uses the same tools you do.",
			text: "Every pipeline tool is also a CLI command, a typed REST endpoint and an MCP tool under the same name. Scoped API keys grant only the abilities you choose.",
			points: [
				"Generate an API key and copy ready-to-paste MCP configs for Claude Desktop, Claude Code, Cursor or Gemini CLI.",
				"The CLI uploads the file, runs the tool and saves the output from any terminal.",
				"The REST API publishes a live OpenAPI 3.1 reference at /docs with generated Go and TypeScript clients.",
			],
			code: {
				label: "Connect Claude Code in one command",
				lines: [
					"claude mcp add transylo -e TRANSYLO_API_KEY=your-key -- transylo mcp",
					"transylo image vectorize --input logo.png --output logo.svg",
					"transylo misc transcribe --input talk.m4a --output transcript.srt",
				],
			},
			links: [
				{ label: "Agents overview", href: "/docs/agents/overview/" },
				{ label: "REST API", href: "/docs/api/overview/" },
				{ label: "MCP", href: "/docs/mcp/overview/" },
			],
			image: screen(
				"/screens/api-reference.webp",
				"The generated OpenAPI reference for Transylo's JSON API.",
			),
		},
		{
			id: "self-host",
			nav: "Self-host",
			eyebrow: "Native desktop · Docker · 2FA · MIT code",
			title: "Run it natively on your desktop, or self-host on your server.",
			text: "The native Go desktop app runs locally on SQLite with no WebView, optional two-factor authentication, and automatic release checks. For teams, deploy the Docker image with Postgres and ClamAV.",
			points: [
				"Native desktop builds for Windows, macOS and Linux on GitHub Releases.",
				"Full two-factor authentication (TOTP + recovery codes) on both web and desktop.",
				"Not for commercial use: FFmpeg, Ghostscript and Poppler are GPL or AGPL, listed in full on /licenses.",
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
