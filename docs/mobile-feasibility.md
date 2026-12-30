# Mobile feasibility study: Android and iOS

Date: 2026-12-28. This is a study. Nothing was implemented.

Statements are marked as **Fact** (checked in source code or on a linked page), **Inference** (reasoning from facts) or **Opinion**. Anything that could not be confirmed says **not verified**.

## Summary

- **A phone cannot run the desktop engine model.** iOS does not let apps spawn processes, and Android only executes code shipped inside the APK. ffmpeg, LibreOffice, Ghostscript, Poppler, qpdf, libvips and yt-dlp as downloaded or installed programs do not carry over.
- **Recommended path (Opinion):** finish the desktop first. Then offer phones a responsive web client (installable PWA) of a self-hosted Toolsusy server, which keeps every tool. In parallel, run a short MyGo spike on a real Android device before committing to a native app. Ship Android before iOS.
- **Do not put the video downloader in a store build.** Both stores prohibit it in practice.

## Platform constraints

### Processes and executable code

- **Fact:** an Apple engineer states that [iOS apps are not allowed to spawn child processes](https://developer.apple.com/forums/thread/747499). `os/exec` engines are therefore not an option on iOS.
- **Fact:** [App Review 2.5.2](https://developer.apple.com/app-store/review/guidelines/) requires self-contained bundles and forbids downloading or executing code that adds features.
- **Fact:** apps targeting Android 10 or later [cannot `execve()` files in their writable home directory](https://developer.android.com/about/versions/10/behavior-changes-10); apps should load only code embedded in the APK.
- **Fact:** Google Play forbids [downloading executable code from outside Play](https://support.google.com/googleplay/android-developer/answer/9888379).
- **Fact:** it is possible to ship executables inside an Android package: [youtubedl-android](https://github.com/yausername/youtubedl-android) (GPL-3.0) bundles yt-dlp, Python and ffmpeg and requires `extractNativeLibs="true"`.
- **Inference:** a few engines could run on Android that way, at the cost of per-ABI builds and a much larger download. It is not a route for iOS. How reliable it is across vendors and Android versions is **not verified**.
- **Fact:** apps targeting Android 15 or later must support [16 KB memory pages](https://developer.android.com/guide/practices/page-sizes) on 64-bit devices; from 2027-02-01 Play blocks updates that do not. Every bundled native library is affected.

### WebAssembly as a substitute

- **Fact:** [wazero](https://github.com/wazero/wazero) (pure Go) compiles WASM to machine code on a fixed list of operating systems that includes `android` but **not** `ios` (`internal/platform/platform.go`), so on iOS it interprets. Its README says the compiler is often about 10 times faster than the interpreter.
- **Inference:** WASM engines such as [go-pdfium's WebAssembly mode](https://github.com/klippa-app/go-pdfium) are usable on Android, and probably too slow for heavy work on iOS. Not measured.

### Background execution

| Mechanism | Time available | Source |
| --- | --- | --- |
| iOS background task when the app leaves the screen | About 30 seconds | [MyGo `Power.KeepRunning`](https://mygo.run/docs/native.md) |
| iOS `BGTaskScheduler` | When the system decides; limits **not verified** | [MyGo background plugin](https://mygo.run/docs/mobile/plugins.md) |
| Android short foreground service | About 3 minutes | [MyGo `Power.KeepRunning`](https://mygo.run/docs/native.md) |
| Android `mediaProcessing` or `dataSync` foreground service | 6 hours per 24 hours on Android 15+ | [Android docs](https://developer.android.com/develop/background-work/services/fgs/timeout) |

**Inference:** long conversions on iOS must assume the app stays in the foreground, and every job must be resumable. Vukem's queue is at-least-once and releases jobs interrupted by shutdown, which helps, but an operating system kill is not a graceful shutdown: each tool must restart cleanly from its input.

### Memory, storage and battery

- **Fact:** whisper.cpp needs about [273 MB of memory for `tiny`, 388 MB for `base`, 852 MB for `small` and 2.1 GB for `medium`](https://github.com/ggml-org/whisper.cpp/blob/master/README.md), plus 75 MiB to 1.5 GiB of disk.
- **Inference:** `base` or `small` are the realistic on-device limits on mid-range phones. Per-app memory ceilings on iOS and Android vary by device and were **not verified**.
- **Inference:** video transcoding and local speech recognition drain the battery and heat the device. Use hardware codecs, limit parallelism well below the core count and pause in low-power mode. No measurements were taken.

## Which current tools can run on a phone

"Local" means on the device with no server. All 66 tools work from a phone when it is a client of a Toolsusy server, subject to upload size and network.

| Tools | Local on Android | Local on iOS | What it takes | Basis |
| --- | --- | --- | --- | --- |
| 13 developer tools (JSON, schema, data convert, diff, hash, password, UUID, Base64, JWT, tokens, LLM clean and cost, chat format) and CPF/CNPJ, fake person | Yes | Yes | Already TypeScript in `resources/js/lib/dev` | Inference: they run in the browser today |
| CEP and CNPJ lookup | Yes, online | Yes, online | A request to the public API | Inference |
| `pixels-to-svg`, `sprite-split`, `sprite-build` | Likely | Likely | Pure Go; decoding very large images needs memory limits | Fact: the packages cross-compile; not run |
| `archive-create`, `archive-extract` | Likely | Likely | Go standard library | Fact: cross-compiles; not run |
| `image-convert`, `image-compress` | With a rewrite | With a rewrite | Platform codecs or Go libraries instead of libvips; fewer formats | Inference |
| `image-vectorize` | With a rewrite | With a rewrite | `vtracer` subprocess (Rust/MIT); compiling as a static library or WASM is **not verified** | Fact and inference |
| `transcribe` | With a rewrite | With a rewrite | `whisper.cpp` subprocess today; native library bindings exist (MIT), bounded by device RAM (`base`/`small`) | Fact and inference |
| `images-to-pdf` | Likely | Likely | Go code or [pdfcpu](https://github.com/pdfcpu/pdfcpu) | Inference; verify which parts call engines |
| PDF merge, split, extract, remove, organise, rotate, crop, watermark, page numbers, protect, unlock | With a rewrite | With a rewrite | Replace the qpdf subprocess with pdfcpu (pure Go, Apache-2.0) | Inference; behaviour differs from qpdf |
| `pdf-sign`, `pdf-forms`, `pdf-repair` | Uncertain | Uncertain | They depend on qpdf today (`internal/pdf/sign.go`); equivalence with another library is **not verified** | Fact and inference |
| `pdf-to-image`, `pdf-to-text`, `pdf-compare` | With a rewrite | With a rewrite | [Android `PdfRenderer`](https://developer.android.com/reference/android/graphics/pdf/PdfRenderer), [PDFKit](https://developer.apple.com/documentation/pdfkit) or PDFium | Inference |
| `pdf-ocr` | With a rewrite | With a rewrite | [ML Kit text recognition](https://developers.google.com/ml-kit/vision/text-recognition/v2) or Apple Vision, then writing the text layer ourselves | Inference; large item |
| `video-convert`, `video-compress`, `video-clip`, `audio-convert`, `video-to-gif` | With a rewrite | With a rewrite | [Media3 Transformer](https://developer.android.com/media/media3/transformer) on Android, AVFoundation on iOS; smaller format matrix | Inference |
| `word-to-pdf`, `powerpoint-to-pdf`, `excel-to-pdf` | No | No | LibreOffice; server only | Inference |
| `pdf-compress`, `pdf-to-pdfa` | No | No | Ghostscript (subprocess and AGPL); server only | Inference |
| `video-download` | No in stores | No in stores | yt-dlp; see store policies | Fact |

About FFmpeg on phones: the usual wrapper, [FFmpegKit, was retired](https://github.com/arthenica/ffmpeg-kit) and its repository archived in July 2026. Its README points to a successor, FFmpegKitNext, which was **not evaluated**.

### What was checked in the code

**Fact:** with `CGO_ENABLED=0`, on Windows, these compiled for both `android/arm64` and `ios/arm64`: Vukem's root, `database` and `queue` packages, and Toolsusy's `internal/pixelsvg`, `internal/spritesheet`, `internal/archive`, `internal/pdf` and `internal/jobs`.

This only proves type checking and compilation. Nothing was linked or run. A real iOS build links with cgo through Xcode, and [`modernc.org/sqlite` does not list iOS or Android](https://pkg.go.dev/modernc.org/sqlite) among its supported platforms, so the database must be proven on devices. MyGo ships a [SQLite plugin](https://mygo.run/docs/plugins/sqlite.md) that uses a native module on phones, but Vukem does not use it today.

## Storage, files and the share sheet

| Topic | Android | iOS | PWA |
| --- | --- | --- | --- |
| Picking files | System picker; MyGo hands the app a copy | Document picker; MyGo hands the app a copy | File input |
| Saving results | `Dialog.SaveCopy` | `Dialog.SaveCopy` | Download |
| Sharing out | `mygo.Share` | `mygo.Share` | Web Share, support varies (**not verified**) |
| Receiving from other apps | MyGo registers a share target for `fileAssociations` | Listed in the Files app; a share extension is a separate app extension | [`share_target`](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Manifest/Reference/share_target) works in Chromium, not in Safari or Firefox ([compat data](https://github.com/mdn/browser-compat-data/blob/main/manifests/webapp/share_target.json)) |
| Persistence | App storage | App storage | [Best effort, can be evicted](https://webkit.org/blog/14403/updates-to-storage-policy/) |
| Secrets | Keystore through `mygo.Secrets` | Keychain through `mygo.Secrets` | No equivalent secure store |

Sources for the MyGo column entries: [phones and tablets](https://mygo.run/docs/mobile.md).

**Inference:** because pickers return copies, a 2 GB video needs about 4 GB or more free during a conversion. Check free space first and delete copies as soon as a job ends.

## Store policies

- **Downloaders, Apple:** [5.2.3](https://developer.apple.com/app-store/review/guidelines/) forbids saving, converting or downloading media from third-party sources such as YouTube without their authorisation.
- **Downloaders, Google:** Play lists as a violation [apps that use a service in a way that breaks its terms](https://support.google.com/googleplay/android-developer/answer/9888379), and also [streaming apps that let users keep unauthorised copies](https://support.google.com/googleplay/android-developer/answer/9888072). [YouTube's terms](https://www.youtube.com/t/terms) prohibit downloading without permission.
- **Web wrappers:** Apple [4.2](https://developer.apple.com/app-store/review/guidelines/) rejects apps that are little more than a repackaged website. A thin client of a server is at risk; on-device tools and native integration lower the risk.
- **AI services:** Apple 5.1.2(i) requires disclosure and explicit permission before personal data goes to third-party AI. Transcription through an API needs a consent step.

## GPL and AGPL in the App Store

- **Fact:** the FSF documented that [App Store terms add restrictions the GPL does not allow](https://www.fsf.org/blogs/licensing/vlc-enforcement), and Apple has removed GPL software before. The article is old; the current terms were not re-analysed here.
- **Inference:** do not link GPL or AGPL code into an iOS build. That rules out GPL builds of ffmpeg, Poppler, Ghostscript, MuPDF and youtubedl-android there.
- **Fact:** FFmpeg's [LGPL checklist](https://ffmpeg.org/legal.html) requires building without `--enable-gpl`, recommends dynamic linking and requires distributing the corresponding source. A build like that loses x264.
- **Inference:** MIT, BSD and Apache-2.0 dependencies (pdfcpu, whisper.cpp, PDFium) are compatible; keep their notices. This is not legal advice.

## Options compared

| | MyGo mobile | PWA | gomobile + native UI | React Native or Flutter + Go core |
| --- | --- | --- | --- | --- |
| Go code reuse | High: same app model as desktop | None locally, except what compiles to WASM; all of it as a server client | High for logic, through bindings | High for logic, through bindings or FFI |
| UI reuse | Web pages in the system web view, or MyGo native UI | The existing React UI | None: two native UIs (Kotlin, Swift) | New UI; React knowledge helps with React Native |
| Platform features | Share, pickers, secrets, notifications, plugins | Limited, especially on iOS | Full | Full, through plugins |
| Local tools | Pure Go plus native modules you write | Browser tools and WASM | Pure Go plus native code | Pure Go plus native code |
| iOS build needs | Mac with Xcode, Apple developer account | Nothing extra | Mac with Xcode | Mac with Xcode (a cloud build service is possible; **not evaluated**) |
| Maturity | Beta, about three months old | Mature standard, uneven support | Old, narrow and slowly evolving | Mature UI frameworks; the Go bridge is custom work |
| Store risk | Normal for native apps | Outside stores; wrapping it for stores risks 4.2 | Normal | Normal |
| Effort (Opinion) | M for Android, plus M for iOS | S | L | L |

### MyGo mobile

- **Facts from the documentation:** the [same app runs on iOS and Android](https://mygo.run/docs/mobile.md), in WKWebView or WebView for web pages, or with GPU-drawn native UI with [tab bars, screen stacks and touch](https://mygo.run/docs/mobile/interface.md). iOS builds need a Mac, Xcode and cgo; Android builds need the SDK, NDK and JDK 17 or later. `mygo build` produces `.ipa`, `.apk` and `.aab`, and [`mygo publish`](https://mygo.run/docs/mobile/building.md) uploads them. There are [plugins](https://mygo.run/docs/mobile/plugins.md) for background work, preferences and SQLite, among others. The desktop updater does not exist on phones.
- **Facts about maturity:** [`1.0.0-beta.17`](https://github.com/egoist/mygo/releases) was released on 2026-12-26, two days before this study; the repository was created on 2026-09-26. [Native modules are marked experimental](https://mygo.run/docs/native-modules.md) and may break in any release. The owner approved this beta for the desktop, to be updated when a stable version ships.
- **Not verified:** whether Vukem's HTTP server and the Inertia pages work unchanged inside the MyGo mobile web view, and the quality of the Android and iOS builds on real devices.
- **Practical blocker (Inference):** this study ran on Windows. Without access to a Mac, iOS cannot be built or tested with any native option.

### PWA

- Cheapest way to get all tools onto a phone, because the server does the work. It needs a reachable server and uploads files to it, which weakens the offline promise unless the server is the user's own machine on the local network (and that needs TLS and authentication).
- Local offline use is limited. [ffmpeg.wasm is several times slower than native when encoding](https://ffmpegwasm.netlify.app/docs/faq/) and is bounded by browser memory.

### gomobile with native UI

- [`gomobile bind`](https://pkg.go.dev/golang.org/x/mobile/cmd/gobind) generates Java and Objective-C bindings, and [only a subset of Go types is supported](https://go.dev/wiki/Mobile). The API has to be designed for the boundary.
- Best platform fidelity, and two user interfaces to maintain.

### React Native or Flutter with a Go core

- React Native calls native code through [TurboModules](https://reactnative.dev/docs/the-new-architecture/pure-cxx-modules); Flutter through [`dart:ffi`](https://docs.flutter.dev/platform-integration/android/c-interop). Either way the Go core is compiled as a native library and bridged by hand, adding a third toolchain.
- One mobile UI for both systems, but separate from the desktop and web UIs.

## Recommended path (Opinion)

1. **Now:** finish the desktop. Keep new tool logic in pure Go packages that do not depend on HTTP or subprocesses where a pure Go library is good enough. That is the preparation mobile needs.
2. **When the web version returns:** make it responsive and installable, and add a share target for Android. This covers phones with every tool.
3. **Spike, about one week, Android only:** MyGo app on a physical mid-range device that opens a file, runs one pdfcpu operation and one `pixels-to-svg` conversion, stores a record in SQLite through Vukem, shares the result and survives being backgrounded.
4. **If the spike passes:** build the small scope below for Android, through Play internal testing.
5. **iOS:** only after Android is in use and a Mac and an Apple developer account are available.

## Small first mobile scope

In:

- images to PDF; PDF merge, split, rotate, reorder and protect;
- image convert and resize (JPEG, PNG, WebP where the platform supports it);
- pixel art to SVG; ZIP create and extract;
- developer tools, CPF/CNPJ, CEP and CNPJ lookup;
- transcription through an API, with consent and a cost estimate.

Out: video download, Office conversion, PDF/A and Ghostscript compression, video transcoding, on-device speech recognition and OCR. Revisit them one at a time, based on use.

Portrait-first screens must be designed and approved before implementation, like the desktop screens.

## Go/no-go criteria

Go from spike to app only if **all** hold on a mid-range Android device. The numbers are proposals.

| Criterion | Threshold |
| --- | --- |
| Build | Reproducible `.aab` from CI, 16 KB page check passing |
| Database | Vukem with SQLite passes its conformance tests on the device |
| Size | Download under 50 MB without speech models |
| Cold start | Under 2 seconds |
| PDF merge | 20 files totalling 100 MB in under 15 seconds, no out-of-memory crash |
| Lifecycle | A job interrupted by backgrounding or a kill resumes or fails cleanly, with no corrupt output |
| Framework | No blocking MyGo bug without a workaround; upgrading one MyGo release costs less than a day |

No-go, or wait for a stable MyGo, if the database or the file flow needs a fork of MyGo or cgo code of our own.

## Main risks

| Risk | Impact | Mitigation |
| --- | --- | --- |
| MyGo API breaks between betas | Rework | Pin the version, keep Go logic independent of MyGo |
| pdfcpu output differs from qpdf | Broken or different PDFs | Shared test fixtures comparing both |
| SQLite on phones | Blocks the app | First item of the spike |
| Store rejection | Delay | No downloader, real native features, clear consent |
| Two codebases for one tool (server engine and mobile library) | Lasting maintenance cost | Keep the mobile scope small |
| Memory kills on large files | Lost work | Size limits per tool, streaming, free-space check |

## Open questions for the owner

- Is the phone meant to work offline on its own, or as a companion of the desktop or a server?
- Is a Mac available, and is an Apple developer account acceptable as a cost?
- Should a downloader build exist outside the stores (sideload or F-Droid)? It would inherit GPL obligations and legal risk.
