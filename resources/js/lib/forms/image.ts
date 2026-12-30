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
  "image-resize": {
    files: "one",
    accept: ["image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/tiff"],
    fields: [
      { name: "width", label: "Width (px)", kind: "number", min: 1, max: 20000, placeholder: "e.g. 1200" },
      { name: "height", label: "Height (px)", kind: "number", min: 1, max: 20000, placeholder: "e.g. 800" },
      {
        name: "percent",
        label: "Scale by percentage (%)",
        kind: "number",
        min: 1,
        max: 400,
        placeholder: "e.g. 50",
        help: "Optional. When set, scales both axes proportionally and overrides width/height.",
      },
      {
        name: "mode",
        label: "Resize mode",
        kind: "choice",
        choices: ["fit", "fill", "exact"],
        help: "fit keeps aspect ratio inside box; fill crops centre to cover; exact stretches.",
      },
      { name: "upscale", label: "Allow upscaling beyond original size", kind: "toggle" },
      { name: "format", label: "Output format", kind: "choice", choices: ["png", "jpeg"], help: "Leave empty to keep original format." },
    ],
    note: "Resizes raster images cleanly with Catmull-Rom resampling.",
  },
  "image-crop": {
    files: "one",
    accept: ["image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/tiff"],
    fields: [
      {
        name: "aspect",
        label: "Aspect ratio preset",
        kind: "choice",
        choices: ["1:1", "16:9", "9:16", "4:3", "3:2", "4:5", "21:9"],
        help: "Pick a preset or leave empty to crop by exact pixel coordinates below.",
      },
      { name: "gravity", label: "Preset anchor", kind: "choice", choices: ["center", "top", "bottom", "left", "right"] },
      { name: "left", label: "Left X (px)", kind: "number", min: 0, max: 20000, placeholder: "0" },
      { name: "top", label: "Top Y (px)", kind: "number", min: 0, max: 20000, placeholder: "0" },
      { name: "width", label: "Crop width (px)", kind: "number", min: 1, max: 20000 },
      { name: "height", label: "Crop height (px)", kind: "number", min: 1, max: 20000 },
      { name: "format", label: "Output format", kind: "choice", choices: ["png", "jpeg"] },
    ],
    note: "Crops to an aspect ratio preset or exact pixel rectangle.",
  },
  "image-rotate": {
    files: "one",
    accept: ["image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/tiff"],
    fields: [
      { name: "degrees", label: "Rotate clockwise", kind: "choice", choices: ["90", "180", "270", "0"] },
      { name: "flip", label: "Flip / mirror", kind: "choice", choices: ["horizontal", "vertical", "both"] },
      { name: "format", label: "Output format", kind: "choice", choices: ["png", "jpeg"] },
    ],
    note: "Rotates by quarter-turns and flips horizontally or vertically.",
  },
  "image-watermark": {
    files: "one",
    accept: ["image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/tiff"],
    fields: [
      { name: "text", label: "Watermark text", kind: "text", required: true, placeholder: "© Your Name" },
      {
        name: "position",
        label: "Position",
        kind: "choice",
        choices: ["bottom-right", "bottom-left", "top-right", "top-left", "center", "tile"],
      },
      { name: "opacity", label: "Opacity (0.05 – 1.0)", kind: "number", min: 0.05, max: 1, step: 0.05, placeholder: "0.45" },
      { name: "scale", label: "Text scale (1 – 8)", kind: "number", min: 1, max: 8, placeholder: "auto" },
      { name: "color", label: "Text colour", kind: "choice", choices: ["white", "black", "red", "yellow", "blue"] },
    ],
    note: "Stamps a semi-transparent text watermark with drop-shadow legibility.",
  },
  "image-meme": {
    files: "one",
    accept: ["image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/tiff"],
    fields: [
      { name: "top_text", label: "Top caption", kind: "text", placeholder: "TOP TEXT" },
      { name: "bottom_text", label: "Bottom caption", kind: "text", placeholder: "BOTTOM TEXT" },
      { name: "scale", label: "Text scale (1 – 8)", kind: "number", min: 1, max: 8, placeholder: "auto" },
      { name: "uppercase", label: "Convert captions to uppercase", kind: "toggle" },
    ],
    note: "Creates classic outlined meme captions automatically wrapped to the image width.",
  },
  "image-blur": {
    files: "one",
    accept: ["image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/tiff"],
    fields: [
      { name: "effect", label: "Effect", kind: "choice", choices: ["blur", "pixelate"] },
      { name: "strength", label: "Strength (1 – 50)", kind: "number", min: 1, max: 50, placeholder: "12" },
      { name: "left", label: "Region X (px)", kind: "number", min: 0, max: 20000, placeholder: "whole image" },
      { name: "top", label: "Region Y (px)", kind: "number", min: 0, max: 20000, placeholder: "whole image" },
      { name: "width", label: "Region width (px)", kind: "number", min: 1, max: 20000, help: "Leave width & height empty to blur the whole image." },
      { name: "height", label: "Region height (px)", kind: "number", min: 1, max: 20000 },
    ],
    note: "Blurs or pixelates sensitive regions (faces, plates, private info) or the entire photo.",
  },
  "image-adjust": {
    files: "one",
    accept: ["image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/tiff"],
    fields: [
      { name: "filter", label: "Filter preset", kind: "choice", choices: ["none", "grayscale", "sepia", "invert", "warm", "cool", "vintage"] },
      { name: "brightness", label: "Brightness (-100 to 100)", kind: "number", min: -100, max: 100, placeholder: "0" },
      { name: "contrast", label: "Contrast (-100 to 100)", kind: "number", min: -100, max: 100, placeholder: "0" },
      { name: "saturation", label: "Saturation (-100 to 100)", kind: "number", min: -100, max: 100, placeholder: "0" },
      { name: "sharpen", label: "Sharpen (0 to 100)", kind: "number", min: 0, max: 100, placeholder: "0" },
      { name: "border_px", label: "Frame border (px)", kind: "number", min: 0, max: 200, placeholder: "0" },
      { name: "border_color", label: "Border colour", kind: "choice", choices: ["white", "black", "gray"] },
    ],
    note: "Applies filters, tone adjustments, sharpening and an optional frame border.",
  },
  "image-upscale": {
    files: "one",
    accept: ["image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/tiff"],
    fields: [
      { name: "scale", label: "Upscale factor", kind: "number", min: 2, max: 4, placeholder: "2", help: "Enlarge by 2x, 3x or 4x (capped at 40 MP output)." },
      { name: "sharpen", label: "Detail sharpening (0 to 100)", kind: "number", min: 0, max: 100, placeholder: "35" },
      { name: "format", label: "Output format", kind: "choice", choices: ["png", "jpeg"] },
    ],
    note: "Enlarges images with Catmull-Rom interpolation and edge sharpening.",
  },
  "image-remove-bg": {
    files: "one",
    accept: ["image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/tiff"],
    fields: [
      { name: "tolerance", label: "Colour tolerance (1 – 100)", kind: "number", min: 1, max: 100, placeholder: "24" },
      { name: "mode", label: "Removal mode", kind: "choice", choices: ["edges", "global"], help: "edges flood-fills from borders to protect interior pixels; global removes everywhere." },
      { name: "color", label: "Background colour", kind: "text", placeholder: "auto (or #FFFFFF)", help: "Leave empty or auto to sample the four corners automatically." },
      { name: "feather", label: "Edge feathering (0 – 10)", kind: "number", min: 0, max: 10, placeholder: "2" },
    ],
    note: "Removes uniform or near-uniform backgrounds and saves a transparent PNG.",
  },
};
