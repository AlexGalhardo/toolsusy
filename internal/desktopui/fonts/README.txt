Embedded font drop-in directory for Transylo's native Go desktop UI.

Place SIL Open Font License (OFL) TrueType/OpenType font files here:
- Inter (e.g. Inter-Regular.ttf, Inter-SemiBold.ttf, Inter-Bold.ttf) + OFL-inter.txt
- Liberation Mono (e.g. LiberationMono-Regular.ttf, LiberationMono-Bold.ttf) + OFL-liberation-mono.txt

Any .ttf, .otf or .ttc file in this directory is automatically embedded via
//go:embed and registered with MyGo's ui.RegisterFont at startup.
When no font binaries are present here, Transylo falls back cleanly to the
platform font stack ("Inter, Segoe UI, sans-serif" and "Liberation Mono, Consolas, monospace").
