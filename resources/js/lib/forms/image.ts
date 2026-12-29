import { type ToolForm } from "../toolForm";

/**
 * The image tools' forms, for the ones whose interface is a field list.
 *
 * image-convert is not here: it has its own page, because choosing a format
 * means reading what this build can actually write from the capability
 * endpoint, and a static choice list cannot do that.
 *
 * The modes here are the server's own, from internal/image. A Go test asserts
 * the two lists agree, so a mode added to the library without being offered —
 * or offered and not implemented — fails CI rather than shipping a select
 * whose values are refused.
 */
export const imageForms: Record<string, ToolForm> = {
  "image-compress": {
    files: "one",
    accept: ["image/png", "image/jpeg", "image/webp", "image/gif"],
    fields: [
      {
        name: "mode",
        label: "Mode",
        kind: "choice",
        choices: ["lossless", "lossy"],
        help: "Lossless keeps every pixel. Lossy trades some of them for a smaller file. Left empty: lossless for PNG and GIF, lossy for JPEG and WebP.",
      },
      {
        name: "quality",
        label: "Quality",
        kind: "number",
        min: 1,
        max: 100,
        placeholder: "the format's default",
        help: "Lossy only. Lower is smaller and softer; 80 is the default and is usually indistinguishable from the original.",
      },
      {
        name: "effort",
        label: "Effort",
        kind: "number",
        min: 1,
        max: 10,
        placeholder: "the encoder's highest",
        help: "How long the encoder may search for a smaller file. Higher is slower and smaller.",
      },
    ],
    note: "The format never changes — use Convert an image for that. Every setting worth trying is run and the smallest file wins, so a lossy compression can come back lossless when that was smaller. A file this encoder cannot beat comes back unchanged, and the conversion says so rather than handing you something larger. Metadata is always removed.",
  },
  "image-vectorize": {
    files: "one",
    accept: ["image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/tiff"],
    fields: [
      {
        name: "preset",
        label: "Preset",
        kind: "choice",
        choices: ["poster", "photo", "bw"],
        help: "Starting profile: poster for graphics and logos, photo for photographs, bw for black-and-white.",
      },
      {
        name: "mode",
        label: "Curve mode",
        kind: "choice",
        choices: ["spline", "polygon", "pixel", "lineart"],
        help: "Spline produces smooth Bezier curves; polygon uses straight edges; pixel preserves sharp grid corners.",
      },
      {
        name: "hierarchical",
        label: "Layering",
        kind: "choice",
        choices: ["stacked", "cutout"],
        help: "Stacked layers shapes on top of each other (smaller SVG); cutout prevents overlapping fills.",
      },
      {
        name: "filter_speckle",
        label: "Filter speckle (px)",
        kind: "number",
        min: 0,
        max: 128,
        placeholder: "4",
        help: "Discard small noise patches below this size in pixels (0 to 128).",
      },
      {
        name: "color_precision",
        label: "Colour precision",
        kind: "number",
        min: 1,
        max: 8,
        placeholder: "6",
        help: "Significant bits per RGB channel (1 to 8). Higher preserves subtle colour variations.",
      },
      {
        name: "gradient_step",
        label: "Gradient step",
        kind: "number",
        min: 0,
        max: 255,
        placeholder: "16",
        help: "Colour difference between gradient layers (0 to 255). Higher makes fewer layers and smaller files.",
      },
      {
        name: "max_colors",
        label: "Maximum colours",
        kind: "number",
        min: 0,
        max: 256,
        placeholder: "automatic",
        help: "Auto-quantize the image to at most N colours before tracing (0 for automatic).",
      },
    ],
    note: "Vectorizes colour raster images into scalable SVG paths using vtracer. For pixel art sprites where every pixel should stay crisp, use Pixel art to SVG instead.",
  },
};
