# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.14.4] - 2027-01-02

### Fixed

- **auth:** Never block or fail sign-in on the system keychain ([2762882](https://github.com/AlexGalhardo/toolsusy/commit/2762882e72e0ebfabd5b79fbbd1e728f4be7efc5))
- **ui:** Read saved wi-fi passwords on request on current macOS ([634320c](https://github.com/AlexGalhardo/toolsusy/commit/634320c145fe361919af4432598881c610d15c71))
- **api:** Keep local-only tools away from relayed clients ([1df3cd6](https://github.com/AlexGalhardo/toolsusy/commit/1df3cd63efab07c432b98d1238e3dd78178121b4))
- **ui:** Say when a network has no readable wi-fi password ([725584f](https://github.com/AlexGalhardo/toolsusy/commit/725584fc493e989aa7fd4548a17f96f37ea19017))
- **ui:** Keep the wi-fi password out of the browser history ([9a181c6](https://github.com/AlexGalhardo/toolsusy/commit/9a181c6cb1278854ec1d5b531f31cdc28b8e6535))

## [0.14.3] - 2027-01-02

### Added

- **ui:** Auto-discover bundled engines and add 1-click install all missing UI ([760f92c](https://github.com/AlexGalhardo/toolsusy/commit/760f92c652e9f9b944a481f7be16253d34122e0e))
- **infra:** Bundle SHA-256 verified permissive core engines in desktop releases ([7745c28](https://github.com/AlexGalhardo/toolsusy/commit/7745c281ea3e07653a68f126f8eb574c73c951ca))
- **infra:** Bundle full offline conversion suite in default desktop releases ([0232fcb](https://github.com/AlexGalhardo/toolsusy/commit/0232fcb7221500f576df5c0f83da0e23571af476))

### Changed

- **ui:** Cache libvips capability probes and avoid redundant argon2id in fast-hash boot ([ddd0636](https://github.com/AlexGalhardo/toolsusy/commit/ddd0636766b2d4d0c5501e6143b1b10267f3426c))

### Fixed

- **infra:** Skip dangling symlinks when bundling engine resource trees ([27d23b1](https://github.com/AlexGalhardo/toolsusy/commit/27d23b1364249a023a9c8c2a1d6167098a67beea))

## [0.14.2] - 2027-01-01

### Added

- **ui:** Add Report on GitHub action to all error and warning banners ([23266f7](https://github.com/AlexGalhardo/toolsusy/commit/23266f7f96e6171a33286c769dd5d89a1cfb8f10))

## [0.14.1] - 2027-01-01

### Added

- **api:** Add multi-format qr code export, html embed and share links ([46be586](https://github.com/AlexGalhardo/toolsusy/commit/46be58689028c2ab17dfb93282393a8842680975))
- **ui:** Add scannable qr preview, markdown preview and google tasks todolist ([130735d](https://github.com/AlexGalhardo/toolsusy/commit/130735d4562b0ef3c22493409d19d4e90ff017b2))

### Changed

- **ui:** Index todo slices without value copies ([d252b59](https://github.com/AlexGalhardo/toolsusy/commit/d252b59b0faa845589a3df521b49d9151f55556b))

### Fixed

- **ui:** Fix macos fullscreen state, compact rail sign-out and system diagnostics ([87204be](https://github.com/AlexGalhardo/toolsusy/commit/87204be2eadd049d7d7d4a0d3e42d5e695c93899))
- **api:** Read grpc stream status after send eof on reflection fallback ([1480414](https://github.com/AlexGalhardo/toolsusy/commit/1480414caa8cf38ce4f30f41364e36b4a5a6e8e3))

## [0.14.0] - 2026-12-30

### Added

- **api:** Add iLoveIMG suite, QR, notes, Wi-Fi, TodoList, network, sysinfo, regex and UI parity ([d1f748b](https://github.com/AlexGalhardo/toolsusy/commit/d1f748b6350ff01b8866982624331d96f130069e))

### Fixed

- **ci:** Update engine test packages and site docs tool counts ([af0e4a3](https://github.com/AlexGalhardo/toolsusy/commit/af0e4a329dc78b9a8fcee5578930eb645e9839ce))
- **deps:** Patch js-yaml GHSA-2xrw-5p2q-h55j in root and site ([7427cf9](https://github.com/AlexGalhardo/toolsusy/commit/7427cf9e79039f07ab1fb07879ba444677e393d7))

## [0.13.0] - 2026-12-29

### Added

- **api:** Add collections, environments and scrubbed history store ([0176ffb](https://github.com/AlexGalhardo/toolsusy/commit/0176ffba22005aa6fa2a085febad636edd301031))
- **telemetry:** Add privacy-safe error reporting engine and docs ([1586220](https://github.com/AlexGalhardo/toolsusy/commit/158622039c46825db854f1b88f3c403ff7e27bad))
- **api:** Add pure-Go REST, GraphQL, JSON-RPC, gRPC, WS, SSE engine ([e6bcf62](https://github.com/AlexGalhardo/toolsusy/commit/e6bcf626ab65a1dbddd57732aec28a02a8be145d))
- **api:** Add web API client workbench, SSRF-safe relay, rich history and telemetry ([b0a6570](https://github.com/AlexGalhardo/toolsusy/commit/b0a6570fdfc22b635af16f4d7bf3ba70cc168697))
- **ui:** Add desktop API client workbench, rich history and error reports ([a219290](https://github.com/AlexGalhardo/toolsusy/commit/a21929097a1e2804679007c2d954687f28a4f009))
- **api:** Add http, graphql, jsonrpc, grpc and collection run CLI commands ([008523a](https://github.com/AlexGalhardo/toolsusy/commit/008523a44497b139319e00ac1727db78064c26e6))
- **api:** Add opt-in --allow-network and --allow-hosts MCP API client tools ([eadbfe7](https://github.com/AlexGalhardo/toolsusy/commit/eadbfe7f51ca733849ab6dc5618f0f16d9bfd8e8))
- **auth:** Enforce DoClip name, email and password bounds across app and web ([c8d0faa](https://github.com/AlexGalhardo/toolsusy/commit/c8d0faa35f5ccab9c1387b093e765e82ab65efc0))
- **ui:** Center auth card, add F11 fullscreen, 80/100/120% zoom and window icon ([bc04fdb](https://github.com/AlexGalhardo/toolsusy/commit/bc04fdb13cc20b1595b6b7e56b82012df9d99d12))
- **ui:** Add 1-click engine installers, History sidebar label and version-only auth footer ([bc9852c](https://github.com/AlexGalhardo/toolsusy/commit/bc9852c566cfc037b8804d92c8e6c677fa970bde))

### Changed

- **api:** Fix gocritic findings in apiclientstore ([9f88c57](https://github.com/AlexGalhardo/toolsusy/commit/9f88c57c5f244b290a9cff61ddc9d8d9f895f54d))

### Fixed

- **ui:** Use white wordmark in dark logo and explicit light source ([44ceb9d](https://github.com/AlexGalhardo/toolsusy/commit/44ceb9dc193a8e0173e9761cb90b8503c49138f5))
- **api:** Isolate vukemtest client per parallel SSRF subtest ([f3d5f97](https://github.com/AlexGalhardo/toolsusy/commit/f3d5f9708f2b4f07c1adaa01297e90f9130f1106))

## [0.12.0] - 2026-12-29

### Added

- **infra:** Preserve existing transylo and vukem-tools data and env vars ([3a0a3d5](https://github.com/AlexGalhardo/toolsusy/commit/3a0a3d55b1e931cd5d969bd1415a90841a61bc1f))
- **ui:** Rename product to Toolsusy across app, desktop UI, API and clients ([77fa6e1](https://github.com/AlexGalhardo/toolsusy/commit/77fa6e1d812c0d8499036fad13ed29afcb8fff3e))
- **ui:** Redesign Toolsusy logo, icons and favicon in FigCraft ([788eec0](https://github.com/AlexGalhardo/toolsusy/commit/788eec013b43b4237f2306f6045980a22f05e450))
- **api:** Add Desktop-MCP design spike, scoped Agents keys, and local devtools prototype ([fe00096](https://github.com/AlexGalhardo/toolsusy/commit/fe000961d2bfd3def39a8c709a9aa6500ca3ee82))

### Changed

- **BREAKING:** **repo:** Rename the go module to github.com/AlexGalhardo/toolsusy ([9c24a43](https://github.com/AlexGalhardo/toolsusy/commit/9c24a43393ff145baa3e47eb702f354ed029a450))
- **ui:** Consolidate web upload/SSE lifecycle, fix Sprite/Download races, and align a11y tokens ([98ae3e4](https://github.com/AlexGalhardo/toolsusy/commit/98ae3e41ff18e8083423c2ccc5e2abf3eb16bae6))
- **docs:** Convert screenshots to WebP, slim search index, and fix docs drift ([169fe57](https://github.com/AlexGalhardo/toolsusy/commit/169fe57c048bb002a48bccefe30723f07e75d68e))
- **ui:** Offload desktop probes and Data tool off UI thread and remove dead Wails code ([700bb77](https://github.com/AlexGalhardo/toolsusy/commit/700bb773852919816420fae4cb7e5b78110fdbad))
- **api:** Fix backend edge bugs, add composite DB indexes, stream pdf.Compare, and close test gaps ([096ed17](https://github.com/AlexGalhardo/toolsusy/commit/096ed1708784b2da01cccaf19258563856c95b1d))
- **ui:** Extract internal/devtools/dataconvert and decompose desktopui state and workbenches ([71cb3cd](https://github.com/AlexGalhardo/toolsusy/commit/71cb3cd12684bf21028ce51f334eb5382b8824b0))

### Fixed

- **ui:** Exclude page tests from Vite bundle and fix schema, ToolForm, and ConversionQueue bugs ([83932a7](https://github.com/AlexGalhardo/toolsusy/commit/83932a791756e02e0fecaa42b98bfb9a1ed03055))
- **pdf:** Wire PDF tools to tools.Engines, enforce sandbox flags, and reject zip symlinks ([958e9d7](https://github.com/AlexGalhardo/toolsusy/commit/958e9d7530e21f3745ba7b7bb9a69cd8b9660bf9))
- **docs:** Repair site security advisories, landing downloads, tests, and CI gate ([87ed2df](https://github.com/AlexGalhardo/toolsusy/commit/87ed2dfdd83c4c1642fde619a9af9ab8b72a6dd0))
- **jobs:** Fix runner pipe race, CPU ceiling, job claims, SSE end, and storage health ([7758582](https://github.com/AlexGalhardo/toolsusy/commit/7758582566145ddcbc58e556e5f5bb1c64c3cab0))
- **ui:** Harden desktop secret scrub and whisper staging, fix 2FA/Save/sign-out bugs ([5ddfaf7](https://github.com/AlexGalhardo/toolsusy/commit/5ddfaf77155021a4e44ac0272ca9160daff96dfd))
- **auth:** Encrypt/scrub PDF passwords and harden API keys, token routes, and MCP serve ([6875a40](https://github.com/AlexGalhardo/toolsusy/commit/6875a40da63c44d7ac9f394e8820a2e778abe9de))
- **bot:** Isolate bot tests with sandbox env for read-only container runs ([e7eedd5](https://github.com/AlexGalhardo/toolsusy/commit/e7eedd5716cf8e88815081fda8e53836acce9407))

### Security

- **docs:** Rename site and docs to Toolsusy and serve from alexgalhardo.github.io/toolsusy ([fd296fe](https://github.com/AlexGalhardo/toolsusy/commit/fd296fe3603ac7b9a2969eae5ea456c8fdfce802))

### build

- **BREAKING:** **infra:** Rename binaries, installers, images and workflows to toolsusy ([b07be6a](https://github.com/AlexGalhardo/toolsusy/commit/b07be6a286f042e6eb03ae4c276435280d54a60a))

## [0.11.0] - 2026-12-29

### Added

- **infra:** Keep the data of an install made before the rename ([c633b29](https://github.com/AlexGalhardo/toolsusy/commit/c633b290ad16eb51eb20ddb13cff419245079469))
- **BREAKING:** **api:** Rename the command line to transylo and read TRANSYLO_ variables ([54bf6d8](https://github.com/AlexGalhardo/toolsusy/commit/54bf6d8295ddc8696bcca1fbbbb92bf9604c56a7))
- **ui:** Call the product Transylo in the app, the api and the written files ([679dbb5](https://github.com/AlexGalhardo/toolsusy/commit/679dbb5b1079bd23d262f384678c59c09fd1aa89))
- **ui:** Build native MyGo desktop UI first slice ([023ed55](https://github.com/AlexGalhardo/toolsusy/commit/023ed5547509c4772bf1d637f1e24f95f2fd00d3))
- **ui:** Launch native MyGo desktop window from cmd/desktop ([c61dc81](https://github.com/AlexGalhardo/toolsusy/commit/c61dc81427f3c8a7a4d3f3581feff9c5b64d6329))
- **ui:** Add pdf merge, video compress, data tool, history, learn and settings screens ([8d38f7d](https://github.com/AlexGalhardo/toolsusy/commit/8d38f7df7aae7f30fb3caa738f2b102f68467a5b))
- **audio:** Add the provider contract and the TXT, SRT and VTT writers of transcription ([cd9953d](https://github.com/AlexGalhardo/toolsusy/commit/cd9953d1acbb5a9e82172d27ae022006ea222b81))
- **ui:** Translate the native desktop UI into English, Portuguese and Spanish ([29a17c5](https://github.com/AlexGalhardo/toolsusy/commit/29a17c5a30b0aa6bb8a3b392dcf8b70811087c9e))
- **ui:** Embed changelog and font loader and count PDF pages accurately ([56aefec](https://github.com/AlexGalhardo/toolsusy/commit/56aefece4c54ec0586a30bf05f0082b13cea1c96))
- **audio:** Accept m4a, aiff, amr and wma recordings ([7aa4daa](https://github.com/AlexGalhardo/toolsusy/commit/7aa4daa8442a2fd8c75f4ed455642b81a391c137))
- **video:** Convert an animated gif to video ([539b596](https://github.com/AlexGalhardo/toolsusy/commit/539b5968d78ecadaf63c57e69f124e61bf8be4db))
- **image:** Rasterize svg through a sanitising rewrite ([110adc1](https://github.com/AlexGalhardo/toolsusy/commit/110adc10b472f0f15885101a3b744c98bbf919eb))
- **pdf:** Read the text of a picture with tesseract ([fa5220b](https://github.com/AlexGalhardo/toolsusy/commit/fa5220b5cac9005a443cdb5c7fe4cac746913a3a))
- **archive:** Extract 7z and RAR 5 archives ([0923d9d](https://github.com/AlexGalhardo/toolsusy/commit/0923d9dcb36cf402f68e161f1312760427740935))
- **audio:** Add the local whisper.cpp transcription engine ([5cdc295](https://github.com/AlexGalhardo/toolsusy/commit/5cdc295109ee4784a8ea0f349076f4263d51fa26))
- **ui:** Give every pipeline tool a screen in the native desktop app ([1855174](https://github.com/AlexGalhardo/toolsusy/commit/1855174a3042f34c9aefcb5aed80c0f02e452e31))
- **ui:** Bring the browser tools and YAML input to the native desktop app ([88ec901](https://github.com/AlexGalhardo/toolsusy/commit/88ec901f0b4931a6a537d5db5c03e927921e218c))
- **auth:** Add two-factor sign-in with recovery codes ([8ee59b9](https://github.com/AlexGalhardo/toolsusy/commit/8ee59b9c7e34681ed69f7556ae5f8dd344cad2c3))
- **audio:** Transcribe audio and video in the web app, the API and the bot ([d5a6ca4](https://github.com/AlexGalhardo/toolsusy/commit/d5a6ca4c2d47821bb7dc2f64071d2d491dd2c517))
- **auth:** Add two-factor sign-in and settings to native desktop app ([5b874d9](https://github.com/AlexGalhardo/toolsusy/commit/5b874d9d07bba3b1440a08f9e210f25b3558f3b7))
- **ui:** Add OFL fonts, update check, MCP key setup, and speech model downloads ([c93caeb](https://github.com/AlexGalhardo/toolsusy/commit/c93caeb8f66881429c81773ec8f4eda525f3d337))
- **image:** Add colour image vectorization with vtracer 1.1.0 ([437ed6a](https://github.com/AlexGalhardo/toolsusy/commit/437ed6a473a9e3fd11287bd0087a074e458649e6))
- **ui:** Switch shipped desktop app from Wails to native MyGo ([53967e0](https://github.com/AlexGalhardo/toolsusy/commit/53967e0c3bab5adf187e5181be0e932d0c0b8188))
- **ui:** Upgrade Transylo landing page with 2D/3D effects and Vukem width ([00a4a72](https://github.com/AlexGalhardo/toolsusy/commit/00a4a72361407724fcdd6ea64b5e86824e69ac18))
- **ui:** Pin desktop sidebar footer links and capture all 13 RPA screens ([c68a09d](https://github.com/AlexGalhardo/toolsusy/commit/c68a09d6c6de5c76fcdb2948c07b5e629df14bb0))
- **ui:** Add 1-click whisper installer, Licenses screen, Agents label, and v0.11.0 ([24f1cd5](https://github.com/AlexGalhardo/toolsusy/commit/24f1cd5597be034d3d74a66130351ff37a8a9704))

### Changed

- **BREAKING:** **repo:** Rename the go module to github.com/AlexGalhardo/transylo ([3188b7d](https://github.com/AlexGalhardo/toolsusy/commit/3188b7da0d5195968051af6291a4eeb10d33d709))
- **BREAKING:** **telemetry:** Publish the metrics under the transylo prefix ([22d93b8](https://github.com/AlexGalhardo/toolsusy/commit/22d93b89cdfd443ca00bcd47458b35b3236fc2e9))
- **repo:** Rename the temporary file prefixes and comments to transylo ([6a85f56](https://github.com/AlexGalhardo/toolsusy/commit/6a85f568287ff1ab7a90fd851fd732f905294171))
- **ui:** Run the native tools through the conversion pipeline ([ca0c26c](https://github.com/AlexGalhardo/toolsusy/commit/ca0c26cab6ddf40e8319e3f290dccdda5b755687))

### Fixed

- **ui:** Atomically reserve unique output files to prevent TOCTOU overwrites ([cca2b2d](https://github.com/AlexGalhardo/toolsusy/commit/cca2b2d17ed8f81509c866d2074dd64b76fbb31b))
- **ui:** Ship every tool again from cmd/desktop and move the native app aside ([fb6cabb](https://github.com/AlexGalhardo/toolsusy/commit/fb6cabb1255b1c52c9b2a2b3f2125407ac3ba037))
- **ui:** Hold the instance lock in the native desktop app ([5a29f03](https://github.com/AlexGalhardo/toolsusy/commit/5a29f03cbe494f57d8a648d1142331d7f207eb85))
- **auth:** Replace the forgeable remembered sign-in and isolate each desktop account ([81d240a](https://github.com/AlexGalhardo/toolsusy/commit/81d240a0ab9a4a9aeff9785c8808043637f739a8))
- **ui:** Refuse data conversions the desktop tool cannot do faithfully ([4e6824f](https://github.com/AlexGalhardo/toolsusy/commit/4e6824f40f496e37619cd71afbea7d87b43869b9))
- **ui:** Use every core by default in the native desktop app ([ffda46a](https://github.com/AlexGalhardo/toolsusy/commit/ffda46ac7eebfc72e543684f7f685fef0da9fd2e))
- **deps:** Update golang.org/x/net and add the 7z, RAR and YAML libraries ([5421f6a](https://github.com/AlexGalhardo/toolsusy/commit/5421f6a27a2fd736bfe411b82e8f8e2c2e1fccd9))
- **ui:** Refuse conversions the web data tool cannot do faithfully ([5593506](https://github.com/AlexGalhardo/toolsusy/commit/5593506f66026afd362dba48ceec76415e59be2f))
- **infra:** Take over the lock of a dead process at once on Windows ([f2b3944](https://github.com/AlexGalhardo/toolsusy/commit/f2b3944bdaa263a18ee7736475afad856a4f18e9))
- **audio:** Keep transcription alive cleanly and isolate temp files ([0e0c7ef](https://github.com/AlexGalhardo/toolsusy/commit/0e0c7ef79c95e1cc51aa43de862e6f4f4631de13))
- **ui:** Harden desktop dev tools, lookup client, and navigation ([e0d389a](https://github.com/AlexGalhardo/toolsusy/commit/e0d389ae8ed06ce569d6a08058f9d43d467f5ef0))
- **repo:** Resolve golangci-lint findings and exclude site build outputs ([e851d9e](https://github.com/AlexGalhardo/toolsusy/commit/e851d9e08bbdf7d2a47b42d405fc03defe04b9c8))
- **ui:** Use common.online key and engine.Runner for macOS whisper install ([41948be](https://github.com/AlexGalhardo/toolsusy/commit/41948bedebd3bde8425e342565f465eeff37d766))
- **auth:** Advance clock between concurrent 2FA replay races to avoid throttle flake ([66296dd](https://github.com/AlexGalhardo/toolsusy/commit/66296dd612e8db88864aac0d10c39ecbdc3f841f))

### build

- **BREAKING:** **infra:** Rename the binaries, installers, images and compose stack ([8eab2ce](https://github.com/AlexGalhardo/toolsusy/commit/8eab2ce13cc10f49ba4680247d3c4406dd1a93cc))
- **BREAKING:** **deps:** Require Bun 1.5 and refuse other package managers ([f422122](https://github.com/AlexGalhardo/toolsusy/commit/f422122bc7db62270dba1f2e296a40ece306e9f3))

## [0.10.0] - 2026-11-22

### Added

- **ui:** Use the new logo and icon in the app and the readme ([75d7652](https://github.com/AlexGalhardo/toolsusy/commit/75d76521d7ef75dce535f3096b4fda10a512368d))
- **infra:** Give the desktop builds the new icon ([d97570d](https://github.com/AlexGalhardo/toolsusy/commit/d97570d7f925cc98ff22161305f84251069628aa))
- **docs:** Rebuild the landing as full-viewport sections ([8901573](https://github.com/AlexGalhardo/toolsusy/commit/8901573269f0853572ac33082dbf0fe1b5852640))
- **docs:** Use the new logo and icon on the site ([a0fc4c7](https://github.com/AlexGalhardo/toolsusy/commit/a0fc4c73de57e7fda454a12812b57bc1df567dd8))

### Fixed

- **infra:** Run the engines on windows without a console of their own ([a3b2cab](https://github.com/AlexGalhardo/toolsusy/commit/a3b2cab7db641ec4c441244ffd699fb0b3f39be1))
- **infra:** Keep the local app running when an engine fails its probe ([b0ea014](https://github.com/AlexGalhardo/toolsusy/commit/b0ea014cbe49c5fb83631da3c00a1efd2bc04031))
- **docs:** Stop the site header overflowing below 1280px ([f395d2f](https://github.com/AlexGalhardo/toolsusy/commit/f395d2f72eccf25900532111d0e6905d6bd6d56c))
- **infra:** Log the mail body in the local compose stack ([fc42029](https://github.com/AlexGalhardo/toolsusy/commit/fc420296a9e4416c9ee44c6acce9e2764889be1a))

## [0.9.0] - 2026-11-22

### Added

- **infra:** Run the whole app in one process on SQLite in local mode ([38fd947](https://github.com/AlexGalhardo/toolsusy/commit/38fd9472284da9c6581361e881b3907197a78508))
- **ci:** Attach the installers, the cli builds and the checksums to the release ([a66110e](https://github.com/AlexGalhardo/toolsusy/commit/a66110e11f0a866a8923021564a37ef84c86a667))
- **ui:** Show the release in the bottom-right corner of every screen ([c2d2ade](https://github.com/AlexGalhardo/toolsusy/commit/c2d2ade0b7ee0aadf3d78544b8cfeef7b602ec7a))
- **auth:** Verify the first local account and show the reset code without mail ([ace708d](https://github.com/AlexGalhardo/toolsusy/commit/ace708da321fc530bc7e8d7b3ea06386ff5c7a84))
- **infra:** Start the server inside the desktop app and stop it on exit ([bcc441a](https://github.com/AlexGalhardo/toolsusy/commit/bcc441acefedb8243b1761355944ea5580820fcd))
- **api:** Drive every tool from the cli and mcp through the http api ([abe0255](https://github.com/AlexGalhardo/toolsusy/commit/abe02553e724db5ef9fd536738ade35e2ccf3a98))
- **ui:** Show the theme as a sun and a moon and link to the documentation ([5eaaf6b](https://github.com/AlexGalhardo/toolsusy/commit/5eaaf6b0eb703f059b7c3385e5f6ed8329afa86e))

### Changed

- **api:** Remove the unused local pdf crop in internal/agent ([4271ce0](https://github.com/AlexGalhardo/toolsusy/commit/4271ce0c1d69c15f52c460d7c34dae958f25f99d))

### Fixed

- **ci:** Bump the clamav and libreoffice pins to the published trixie versions ([5d571a8](https://github.com/AlexGalhardo/toolsusy/commit/5d571a843516eac9f3fb983fa7b91eef43219d46))
- **infra:** List util-linux on the licences page and test every engine rule ([1847926](https://github.com/AlexGalhardo/toolsusy/commit/18479269701f8a6f7ab67578ef97c505ff77eab0))
- **auth:** Write the local reset code to a file instead of handing it out ([7e67232](https://github.com/AlexGalhardo/toolsusy/commit/7e6723283f51807071b8509d52cba6348d0fd1c8))
- **api:** Point the OpenAPI overview at the documentation site ([0351569](https://github.com/AlexGalhardo/toolsusy/commit/0351569fdcd60f419799c02078707d8ac55499ad))
- **ci:** Build the Windows installer from a native staging directory and test it ([8bef7c9](https://github.com/AlexGalhardo/toolsusy/commit/8bef7c9f3c8248fc70b12cb93c359ab9b5cfe33c))
- **infra:** Reduce the nesting of the limits parser in the engine test ([f038079](https://github.com/AlexGalhardo/toolsusy/commit/f038079f373aec0e5c2c018dec5a4125728c8bae))
- **video:** Cap the ffmpeg encoder threads so 1080p compression fits the memory limit ([dcfdcc2](https://github.com/AlexGalhardo/toolsusy/commit/dcfdcc27a02265ed918e0b7a0dd74066befcdee7))
- **api:** Harden the cli and the MCP server after the QA pass ([a5315e8](https://github.com/AlexGalhardo/toolsusy/commit/a5315e8046e6a7f8fe9b9435bc8a55fe89c34daf))
- **api:** Regenerate the clients for the resource field of a token ([3b304b9](https://github.com/AlexGalhardo/toolsusy/commit/3b304b9be884eef8ca4d3561a72b932000c4fb8b))
- **infra:** Make the desktop start robust and say why when it cannot ([0a8289a](https://github.com/AlexGalhardo/toolsusy/commit/0a8289aa45fb48d8e6c7627d172594c0b4b1b9e5))
- **ui:** Keep large numbers exact and report JSON errors at the bad character ([bc94774](https://github.com/AlexGalhardo/toolsusy/commit/bc9477491a4220648926100ac00e28ffcd48f30d))
- **ui:** Meet the contrast ratio, fit /licenses at 360px and show the server's sentence ([b61439d](https://github.com/AlexGalhardo/toolsusy/commit/b61439d79661ef1910c703729698401b82d32aef))
- **auth:** Keep the session after a password change and say reset code locally ([3f7fb24](https://github.com/AlexGalhardo/toolsusy/commit/3f7fb249794c8b1fa2cbddef5fa8e897e8b93e80))
- **ui:** Stop advertising passphrases the password tool does not make ([17e5525](https://github.com/AlexGalhardo/toolsusy/commit/17e552572fe600efbc507d5b9432b6eb37582bef))

## [0.8.0] - 2026-11-18

### Added

- **docs:** Document this toolbox on the static site ([c62d133](https://github.com/AlexGalhardo/toolsusy/commit/c62d1335f1f120167f8a115b5a2f8041c3bd43d9))

### Fixed

- **ui:** Show the release when the desktop window cannot reach the app ([f05896e](https://github.com/AlexGalhardo/toolsusy/commit/f05896edec30897411300e4162a9741b52add3ca))
- **ui:** Correct the release label, auth copy, dates, and buttons ([bc0ef7e](https://github.com/AlexGalhardo/toolsusy/commit/bc0ef7e036051ca8d9dc759ac1515b1542fdd2f7))
- **downloader:** Send platform names the download page can read ([925558d](https://github.com/AlexGalhardo/toolsusy/commit/925558da5b552e79b1efa73b738d0d56c658833e))
- **pdf:** Print crop usage when the input or output is missing ([a7c646c](https://github.com/AlexGalhardo/toolsusy/commit/a7c646c685374396e6a4a394a435686de429715d))
- **ui:** Close the offline page when the desktop window fails to open ([a598524](https://github.com/AlexGalhardo/toolsusy/commit/a5985244bff5a02435d1d1030e029c0195828614))

## [0.7.0] - 2026-11-17

### Added

- **ui:** Use a shadcn button on the shared tool form ([9ad0231](https://github.com/AlexGalhardo/toolsusy/commit/9ad0231e4b06476a5d3036f1533a2f5c01a54d7d))
- **api:** Crop a PDF from the CLI, the local HTTP API, and MCP ([a1440c3](https://github.com/AlexGalhardo/toolsusy/commit/a1440c3200851d803b28a357d30488693716b2ef))
- **ui:** Host the web UI in a Wails v3 window ([0662538](https://github.com/AlexGalhardo/toolsusy/commit/06625388bb4ac58cacc649ba47b9d7b6cfc75e04))
- **release:** Install only a newer release after the checksum matches ([5801f86](https://github.com/AlexGalhardo/toolsusy/commit/5801f8687f0e6d4f3f5f3c5ef19df3244d476f98))
- **docs:** Add the static Astro 7.4 site and the Pages workflow ([d8ee931](https://github.com/AlexGalhardo/toolsusy/commit/d8ee931081707ceeed2fa4caf96725bd2ced4365))

### Fixed

- **pdf:** Close the qpdf json file before the subprocess replaces it ([37fa19d](https://github.com/AlexGalhardo/toolsusy/commit/37fa19dd33ff746fec78da295584319fc02be495))

## [0.6.0] - 2026-11-14

### Added

- **upload:** Cap the live bytes one account may store ([4bda77c](https://github.com/AlexGalhardo/toolsusy/commit/4bda77cde4acc99d74435b7ab590d19520cead37))

### Changed

- **archive:** Drop the discarded create result ([12e9218](https://github.com/AlexGalhardo/toolsusy/commit/12e9218c7d5e646bd8db38cc74218aba790c8d4e))

### Fixed

- **image:** Bound openmp threads and malloc arenas for libvips ([ae86941](https://github.com/AlexGalhardo/toolsusy/commit/ae869419b248eeacac3bfdbe599b07f6b329bf4e))
- **api:** Regenerate the Go and TypeScript clients for vukem v0.41 ([fc9cdd4](https://github.com/AlexGalhardo/toolsusy/commit/fc9cdd467f0d53196c527d6258fc9605f2c66731))
- **infra:** Run conversion engines in an empty network namespace ([520862e](https://github.com/AlexGalhardo/toolsusy/commit/520862ef41d0582613327f034c2a54350427d777))
- **upload:** Refuse to boot in production without a malware scanner ([f18813d](https://github.com/AlexGalhardo/toolsusy/commit/f18813db6517dcd6b855c2cb2e1cfa36bdac1794))
- **upload:** Keep a finished upload 30 minutes, longer than a result ([3fbeeb9](https://github.com/AlexGalhardo/toolsusy/commit/3fbeeb9a4b49d3219c06d57e1f2a1a9d4cfdced3))
- **api:** Hide versions on the anonymous deep health check and rate limit it ([07a4d0b](https://github.com/AlexGalhardo/toolsusy/commit/07a4d0b03f85eaabb2fb40ca7a148c6b70ee681d))
- **jobs:** Admit a conversion against the daily budget inside the submit transaction ([5412ea7](https://github.com/AlexGalhardo/toolsusy/commit/5412ea7fdb4f844e90dd717eacfcf978a078249b))
- **repo:** Compare the no-rows error with errors.Is ([6108f87](https://github.com/AlexGalhardo/toolsusy/commit/6108f8797befeef4aeef86ccb752e5c6ed47a311))
- **auth:** Key the throttle by address when a login body is not JSON ([35be66d](https://github.com/AlexGalhardo/toolsusy/commit/35be66da392b13b09d2cadec54c35401ff554c68))
- **ci:** Make the engine test script executable ([ae68895](https://github.com/AlexGalhardo/toolsusy/commit/ae688950da1854e19ef386381ecf14ab8afd2fdc))

### Security

- **infra:** Pin libreoffice to the current trixie security release ([0eef735](https://github.com/AlexGalhardo/toolsusy/commit/0eef73555c8f1bdeece1840a3f7ff5dd1f2f4296))

## [0.5.0] - 2026-11-02

### Added

- **ui:** Add a sidebar with grouped tools, Ctrl+K search and the developer tools ([f02060e](https://github.com/AlexGalhardo/toolsusy/commit/f02060e9f020dad5ef28c9676d9679d8bc85f673))
- **pdf:** Convert Office documents, recognise scans, fill forms and sign with a certificate ([19f104c](https://github.com/AlexGalhardo/toolsusy/commit/19f104c55796f0429dfe200556318fec942936f8))
- **bot:** Sign each person in from the chat and serve the tools from button menus ([d4772e4](https://github.com/AlexGalhardo/toolsusy/commit/d4772e4ed5f0cffa91cf9e0cf0562b0ba8f3f09b))
- **bot:** Ask MP4 or MP3, then full video or 60-second cuts ([139a80d](https://github.com/AlexGalhardo/toolsusy/commit/139a80d8623bcf42ce57c77326da0e7005ba28d9))

### Fixed

- **jobs:** Resolve the job working directory absolutely ([1074b84](https://github.com/AlexGalhardo/toolsusy/commit/1074b84a58994a94996a3773ffac237d0c3bdcd7))
- **ui:** Leave the Inertia app to reach the API reference ([dcc02b4](https://github.com/AlexGalhardo/toolsusy/commit/dcc02b4b26190444a55a274417d11706fc5ff926))
- **infra:** Name the signal when an engine is killed ([73c529c](https://github.com/AlexGalhardo/toolsusy/commit/73c529cccf1e66dacaae80bdd1c4a6eb2e9d3769))
- **deps:** Override markdown-it past two quadratic-time advisories ([76a2104](https://github.com/AlexGalhardo/toolsusy/commit/76a2104c3676fd674754898bd0edcaefb50b2053))
- **infra:** Build on Go 1.27.3 for the crypto/x509 advisory GO-2026-6809 ([c838452](https://github.com/AlexGalhardo/toolsusy/commit/c838452ac2123244e1872a70a0fe551cf6dec553))
- **infra:** Stop an engine probe from waiting on a child that holds its pipe ([49de10e](https://github.com/AlexGalhardo/toolsusy/commit/49de10e9e7ca6fc51f99547807c653e432eaaea0))
- **ui:** Stack the theme options with the icon beside its name ([c758159](https://github.com/AlexGalhardo/toolsusy/commit/c7581592ee3bdc7a169c28ea45ed8130a2b0ab99))

## [0.4.0] - 2026-10-19

### Added

- **archive:** Create and extract ZIP, TAR, TAR.GZ and GZ ([9910ab2](https://github.com/AlexGalhardo/toolsusy/commit/9910ab2d2ccbf7ad80908abfcd42b3e0564c01fe))
- **ui:** Rebuild the header for a phone ([4e5601c](https://github.com/AlexGalhardo/toolsusy/commit/4e5601c3d53d1a8d23109d6b5500009a0db14457))
- **image:** Compress an image without changing what it is ([0bdab01](https://github.com/AlexGalhardo/toolsusy/commit/0bdab0137f067793abe9b73562688d886ac5d3ee))
- **sprite:** Write the five atlas formats a game engine imports ([ef48497](https://github.com/AlexGalhardo/toolsusy/commit/ef48497ddb598468494b9609782bb0615222a9c9))
- **sprite:** Ship sprite-split and sprite-build ([9683835](https://github.com/AlexGalhardo/toolsusy/commit/9683835209e400178556f8c9ebf547c2dc682d5c))
- **ui:** Draw the grid over the sheet, and show the packed result ([a760ebe](https://github.com/AlexGalhardo/toolsusy/commit/a760ebe69a4c0ac30481d3205ddbad7b126c5f58))
- **ui:** Serve /sitemap.xml ([9c60315](https://github.com/AlexGalhardo/toolsusy/commit/9c60315ba99e5007400eb50a58f584aed7ba9510))

### Changed

- **ui:** Lift the generic tool form out of the pdf domain ([2c72fba](https://github.com/AlexGalhardo/toolsusy/commit/2c72fbaf2abd957d7afb73150a8329cc172d15c9))
- **ui:** Trim the header to what it is for ([a6e1c04](https://github.com/AlexGalhardo/toolsusy/commit/a6e1c04bac59724230f85c993babf88e27037bc8))
- **ui:** Drop the header links that duplicate what is already there ([e4a5ed7](https://github.com/AlexGalhardo/toolsusy/commit/e4a5ed7cbb505599f5a50cf796330e6d60ffd1fc))

### Fixed

- **api:** Authenticate the app's own pages, render every PDF page, show the new key ([7b3023d](https://github.com/AlexGalhardo/toolsusy/commit/7b3023df67fc100dd496ca1169794ae1181f5e17))
- **infra:** Resolve the engine probe directory per boot and absolutely ([cd2b97f](https://github.com/AlexGalhardo/toolsusy/commit/cd2b97fb3cde97f3011776aca098f4668dff983d))
- **jobs:** Keep a failure's specific message on the conversion ([c88c07c](https://github.com/AlexGalhardo/toolsusy/commit/c88c07c94349339322805c2bc040ffdb47133042))
- **image:** Turn on PNG row filters, which were off on every PNG written ([5f6ba8e](https://github.com/AlexGalhardo/toolsusy/commit/5f6ba8e1deeac9bab1104d57c617660eba366f11))
- **jobs:** Give a conversion somewhere to say what it did ([af38a46](https://github.com/AlexGalhardo/toolsusy/commit/af38a469247d45974544e787749cab5b827e4488))
- **ui:** Allow blob: images, so a dropped file can be previewed ([ca21f29](https://github.com/AlexGalhardo/toolsusy/commit/ca21f2905b6590aac69e2083a016025a455f7c5c))
- **infra:** Size the engine process limit from what the UID already owns ([6ea47c1](https://github.com/AlexGalhardo/toolsusy/commit/6ea47c1e4ce770e4ca6c75288f59acd1fb2d6f24))
- **image:** Keep the cause when the engine printed nothing ([09cf93c](https://github.com/AlexGalhardo/toolsusy/commit/09cf93c2031b4bca0fdb4ba82298ac7762b0ccfa))

### Security

- **repo:** Close the five stale vukem workarounds ([c3e896b](https://github.com/AlexGalhardo/toolsusy/commit/c3e896bf770d2106371951f77d199c4068a51b0a))

## [0.3.0] - 2026-10-19

### Added

- **downloader:** Drive yt-dlp behind a closed platform list ([9a35aa6](https://github.com/AlexGalhardo/toolsusy/commit/9a35aa6acab41cc0cead78b3f4cb97b99c47754e))
- **editor:** Trim, crop and split video through ffmpeg and ffprobe ([34ade9c](https://github.com/AlexGalhardo/toolsusy/commit/34ade9c1d6eee7de0015f10b4ffbbfb78329939c))
- **api:** Expose downloading, cutting and compressing over the API ([9e8473c](https://github.com/AlexGalhardo/toolsusy/commit/9e8473cf7c5c08e367eb65880f95882c1dba1a5d))
- **bot:** Add the Telegram front end as its own binary ([0f2081a](https://github.com/AlexGalhardo/toolsusy/commit/0f2081a633e2249bd7e850376ac0046f96b96eb0))
- **ui:** Add the video download page ([8464ed1](https://github.com/AlexGalhardo/toolsusy/commit/8464ed13c7b9c164b95b61f5a045d83f395de784))
- **ui:** Add the cut, crop and compress pages ([52cc67a](https://github.com/AlexGalhardo/toolsusy/commit/52cc67a513d00ce3c7dcfca203a8b862759d20e8))
- **repo:** Merge the s3 download, cut and compress tools ([920df2d](https://github.com/AlexGalhardo/toolsusy/commit/920df2ddcd58eddfe984dbd47908cf6c4bd4dd06))
- **sprite:** Split a sheet into frames with an atlas description ([0ef89e8](https://github.com/AlexGalhardo/toolsusy/commit/0ef89e8cafecd46f314f5af9dd40f2a390b065bd))
- **sprite:** Build a sheet from an archive of frames ([07d5ff4](https://github.com/AlexGalhardo/toolsusy/commit/07d5ff4945a4457f1ec30b02014e41016b816350))
- **repo:** Merge the s5 sprite sheet groundwork ([28ea557](https://github.com/AlexGalhardo/toolsusy/commit/28ea557819599e51190c489d662662802ca89266))
- **repo:** Register the media and pdf tools and land the shared seams ([cf211e8](https://github.com/AlexGalhardo/toolsusy/commit/cf211e85f6e9454c506e4e24772ad8e3d4b9eb76))
- **auth:** Drop email confirmation as a gate and probe outside WORK_DIR ([5588bb4](https://github.com/AlexGalhardo/toolsusy/commit/5588bb4793bd42f8090f15cb332516049119bafb))
- **auth:** Put password sign-in behind PASSWORD_AUTH, leaving Google ([642610e](https://github.com/AlexGalhardo/toolsusy/commit/642610e7ef3c970ebffa6b618e68ea8f0999c3fd))

### Fixed

- **downloader:** Hold the platform allowlist at the tool boundary ([fee6eb6](https://github.com/AlexGalhardo/toolsusy/commit/fee6eb6968a2281674906881dfc76268c6bcce1d))
- **editor:** Refuse an output name that is a path rather than a file name ([4f4e83c](https://github.com/AlexGalhardo/toolsusy/commit/4f4e83c782fb51ce065d54b628955aa9604862b9))
- **infra:** Pin every engine's temp directory to its own job directory ([03e3336](https://github.com/AlexGalhardo/toolsusy/commit/03e3336b9c855acbebaff522a1fb770da10db4c3))
- **downloader:** Ask yt-dlp for progress, which --quiet was suppressing ([34e04e1](https://github.com/AlexGalhardo/toolsusy/commit/34e04e1f897975fbb0ad9215f36d0559cae89096))
- **ui:** Keep the sign-in pages registered and send missing pages home ([d53faeb](https://github.com/AlexGalhardo/toolsusy/commit/d53faeba2fd4f52031ad49a34a8f37bb6fcbd0f9))

## [0.2.0] - 2026-10-18

### Added

- **api:** Give each tool its own typed submit route ([893f356](https://github.com/AlexGalhardo/toolsusy/commit/893f35675dd2854099b0bcb71409725f48755c33))
- **jobs:** Meter processing time against a daily budget per account ([b9a640c](https://github.com/AlexGalhardo/toolsusy/commit/b9a640c41cc546ad49922fdbea384a934ef17a67))
- **ui:** Build the shell as an instrument, not a landing page ([e7bfa2b](https://github.com/AlexGalhardo/toolsusy/commit/e7bfa2b676aab5bac701447dd922a70abdda17ca))
- **ui:** Upload, watch and download a conversion ([d87f0f7](https://github.com/AlexGalhardo/toolsusy/commit/d87f0f7e2fcd86b7e1280c119ee1242fb3771a01))
- **infra:** Run every engine as a limited subprocess in a pinned container ([b1752db](https://github.com/AlexGalhardo/toolsusy/commit/b1752dbe7001a53002022de23f8e229d2e6f1b75))
- **infra:** Separate the liveness probe from the dependency check ([16f9a98](https://github.com/AlexGalhardo/toolsusy/commit/16f9a986f06f4dad1c27d345b89af7c501a9ceac))
- **ui:** Add the account area ([31bc883](https://github.com/AlexGalhardo/toolsusy/commit/31bc8837f2978a6b3c6557fd5c0c64e85130609c))
- **image:** Add the libvips conversion and edit driver ([2ea6f31](https://github.com/AlexGalhardo/toolsusy/commit/2ea6f31dfa80fb4ad408e39a32996997215a05df))
- **video:** Add the ffmpeg conversion drivers for video and audio ([41488aa](https://github.com/AlexGalhardo/toolsusy/commit/41488aadc48941dcec5dab7e4b1216c2d72cf705))
- **api:** Add the image, video and audio tools, routes and capability endpoints ([f1bf76a](https://github.com/AlexGalhardo/toolsusy/commit/f1bf76ae60e3eca312a012f83488fc33e2376547))
- **ui:** Add the image, video, audio and GIF tool pages ([1363af1](https://github.com/AlexGalhardo/toolsusy/commit/1363af1150c8bcef25ad6a66d71bc24d6d50dc3b))
- **repo:** Merge the s4 image, video and audio tools ([790201c](https://github.com/AlexGalhardo/toolsusy/commit/790201cb6a9299b43e4d8fbb9ac7f3ed3c47f1bc))
- **pdf:** Publish the PDF catalogue with every decision and its reason ([a06fe9a](https://github.com/AlexGalhardo/toolsusy/commit/a06fe9a48638c774c32d077e90ad1ae6a9e8c527))
- **api:** Add a typed submit route for each PDF tool ([6e1706e](https://github.com/AlexGalhardo/toolsusy/commit/6e1706eb40ae6bffaa08dcb028d9194f56fed55e))
- **ui:** Add one data-driven page for every PDF tool ([8cfaee4](https://github.com/AlexGalhardo/toolsusy/commit/8cfaee46fc9e67ac424df7f25aeec81104446c50))
- **repo:** Merge the s6 pdf tools ([a251034](https://github.com/AlexGalhardo/toolsusy/commit/a251034ce5aad16cdb8b6e3e4c386c50244df55c))

### Changed

- **repo:** Register tools and catalogue entries per domain ([0095342](https://github.com/AlexGalhardo/toolsusy/commit/00953427e4c76ec68787baf53a549a71ee173c95))
- **pdf:** Record every PDF path's figures from the production image ([5a48f22](https://github.com/AlexGalhardo/toolsusy/commit/5a48f228f823d3ce8b7272b99920fac06efb8db2))

### Fixed

- **ui:** Count password length the way the server counts it ([9b6f100](https://github.com/AlexGalhardo/toolsusy/commit/9b6f1000678fbd55e349ef3f4f51d7daa3c4df85))
- **infra:** Read an engine's version from stderr too ([3585e75](https://github.com/AlexGalhardo/toolsusy/commit/3585e75d0da0b1f0fecb55f3e201bb81c10839ef))
- **BREAKING:** **video:** Constrain every value spliced into an engine sub-language ([49be6f4](https://github.com/AlexGalhardo/toolsusy/commit/49be6f458ce72ba560856b75b9db85acc05c5bc7))
- **video:** Bound SVT-AV1's own thread pool and stop blaming the file for it ([3ff5f35](https://github.com/AlexGalhardo/toolsusy/commit/3ff5f35ea8c078ea0f4775c7a9690f16face6275))
- **jobs:** Report a permanent failure to the queue with queue.ErrPermanent ([5bbb089](https://github.com/AlexGalhardo/toolsusy/commit/5bbb089bfaca95f8b0e1a7baad7b039288f637e6))
- **jobs:** Settle a conversion on its last attempt instead of waiting for the reaper ([698356f](https://github.com/AlexGalhardo/toolsusy/commit/698356f9c06fdc3e7dee53d960d895001204acf0))
- **pdf:** Settle a cancelled conversion instead of releasing it ([be4d80b](https://github.com/AlexGalhardo/toolsusy/commit/be4d80b23f559ff6cc552090f835286bf8851575))

### Security

- **telemetry:** Export conversion traces and metrics, with secrets scrubbed ([d259fd2](https://github.com/AlexGalhardo/toolsusy/commit/d259fd252c3381352c25fb86ad080acc3c5fc9c5))
- **infra:** Assert the HTTP hardening instead of assuming it ([20fcc77](https://github.com/AlexGalhardo/toolsusy/commit/20fcc773e0fc646c66bbac351d2106244306ffc9))
- **pdf:** Add the engine-backed PDF conversion library ([c304ae4](https://github.com/AlexGalhardo/toolsusy/commit/c304ae4c695255f04dfafdd9a6063a2bf878b132))
- **pdf:** Register nineteen PDF tools behind one implementation ([c5a3b36](https://github.com/AlexGalhardo/toolsusy/commit/c5a3b36472c811cceeac4269fa2d32f6d7ee9ee9))

## [0.1.0] - 2026-10-18

### Added

- **repo:** Scaffold the vukem-tools foundation on vukem v0.28.0 ([7e7bfd0](https://github.com/AlexGalhardo/toolsusy/commit/7e7bfd00b21f227d2941ccbc7701bb06c267c8a1))
- **infra:** Run on postgres in every environment ([3047887](https://github.com/AlexGalhardo/toolsusy/commit/304788750a7cad673274efd5447ae33a7c669f30))
- **jobs:** Add the conversions, files and usage counter tables ([a0fe677](https://github.com/AlexGalhardo/toolsusy/commit/a0fe677a8d8374b03e91ee2e550f0a43c06f6de3))
- **apikeys:** Scope every API key to the tools it may use ([dd28448](https://github.com/AlexGalhardo/toolsusy/commit/dd28448c260d1e7a93ef472bfe879ef8a2596bd3))
- **infra:** Report every dependency on the deep probe and name the deploy ([0604b5c](https://github.com/AlexGalhardo/toolsusy/commit/0604b5cbbbcd70892aacc3c34949c5da2303387c))
- **auth:** Enforce the password policy and show it while typing ([10705d7](https://github.com/AlexGalhardo/toolsusy/commit/10705d7a65b571fd121a6b1d74831f819d90d9f7))
- **auth:** Sign in with Google ([856fb5c](https://github.com/AlexGalhardo/toolsusy/commit/856fb5cbdc7c8bdd3e4ea054b04ee1205c1f14a5))
- **api:** Generate the OpenAPI document and serve the Scalar reference ([6087cdf](https://github.com/AlexGalhardo/toolsusy/commit/6087cdfd4abeb269b539906e20798f50afa06006))
- **pixelsvg:** Add the pixels-to-svg conversion library ([d53feff](https://github.com/AlexGalhardo/toolsusy/commit/d53feff90267aed48dc8ff762cd6b2b2b3f838c6))
- **jobs:** Generate sortable conversion ids ([0b20a12](https://github.com/AlexGalhardo/toolsusy/commit/0b20a12e95d5a4e2c02506e5517fe72191f629eb))
- **jobs:** Define the conversion state machine and error taxonomy ([847708f](https://github.com/AlexGalhardo/toolsusy/commit/847708f43f68fe3135bf2491d003a66f1b499854))
- **jobs:** Carry progress between processes over LISTEN/NOTIFY ([cadb3ab](https://github.com/AlexGalhardo/toolsusy/commit/cadb3abdebb7d917cfad36a24474b4089a4fc364))
- **jobs:** Run conversions through the queue with progress and cancellation ([4716c15](https://github.com/AlexGalhardo/toolsusy/commit/4716c1525bf29d23ff00b26d95c99ebef31fe714))
- **jobs:** Expose conversions over the API with a progress stream ([d50c086](https://github.com/AlexGalhardo/toolsusy/commit/d50c08693ef9a2b7ff25d9b7cae94bebf38a9745))
- **upload:** Identify files by their bytes, not their name ([2a301d7](https://github.com/AlexGalhardo/toolsusy/commit/2a301d7d1ef318b7903eb36c9700ea730e8231d0))
- **storage:** Keep results in the bucket behind expiring signed links ([d06a70d](https://github.com/AlexGalhardo/toolsusy/commit/d06a70de6f02904fa295f9826d562d02058f8a8d))
- **upload:** Accept resumable uploads, scan them, and serve expiring downloads ([193e932](https://github.com/AlexGalhardo/toolsusy/commit/193e932dec1ac8b91bb6adcfa24e880fd8c1c69d))
- **pixelsvg:** Submit a conversion and run it end to end ([b9c6a1e](https://github.com/AlexGalhardo/toolsusy/commit/b9c6a1e3425a3fd693d7cfa90df36fcce228f6b9))

### Changed

- **infra:** Read the container CPU quota in one place ([08ebce9](https://github.com/AlexGalhardo/toolsusy/commit/08ebce9505750c0961aa0e6ac8bcc797ec6e757f))

### Fixed

- **ui:** Title the pages after the app, not after the framework ([91fee25](https://github.com/AlexGalhardo/toolsusy/commit/91fee2555b982ff907462778fae6d675d8c2718b))

### Security

- **repo:** Add the security policy, contributing guide and code of conduct ([748d3bc](https://github.com/AlexGalhardo/toolsusy/commit/748d3bc53f0688273dd600b4f296d17908ac6ba1))
- **repo:** Plan PDF parity with iLovePDF and cut the result lifetime to 5 minutes ([65e2bed](https://github.com/AlexGalhardo/toolsusy/commit/65e2beda2fa227e049ddb4c54745ca1d98644e40))

### merge

- OpenAPI document and Scalar API reference ([8e3918b](https://github.com/AlexGalhardo/toolsusy/commit/8e3918b5b33675e837ddd3e7969ba0c9110a208f))

[0.14.4]: https://github.com/AlexGalhardo/toolsusy/compare/v0.14.3...v0.14.4
[0.14.3]: https://github.com/AlexGalhardo/toolsusy/compare/v0.14.2...v0.14.3
[0.14.2]: https://github.com/AlexGalhardo/toolsusy/compare/v0.14.1...v0.14.2
[0.14.1]: https://github.com/AlexGalhardo/toolsusy/compare/v0.14.0...v0.14.1
[0.14.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/AlexGalhardo/toolsusy/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/AlexGalhardo/toolsusy/releases/tag/v0.1.0
