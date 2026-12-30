package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/AlexGalhardo/vukem/z"

	"github.com/AlexGalhardo/toolsusy/app/abilities"
	"github.com/AlexGalhardo/toolsusy/internal/files"
	"github.com/AlexGalhardo/toolsusy/internal/imagelab"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
)

// Tool identifiers for the pure-Go image editing suite (iLoveIMG parity).
const (
	NameImageResize    = "image-resize"
	NameImageCrop      = "image-crop"
	NameImageRotate    = "image-rotate"
	NameImageWatermark = "image-watermark"
	NameImageMeme      = "image-meme"
	NameImageBlur      = "image-blur"
	NameImageAdjust    = "image-adjust"
	NameImageUpscale   = "image-upscale"
	NameImageRemoveBG  = "image-remove-bg"
)

// imageEditTools returns all pure-Go image editing tools.
func imageEditTools(f *files.Store) []jobs.Tool {
	return []jobs.Tool{
		newImageLabTool(f, NameImageResize, validateImageResize, runImageResize, false),
		newImageLabTool(f, NameImageCrop, validateImageCrop, runImageCrop, false),
		newImageLabTool(f, NameImageRotate, validateImageRotate, runImageRotate, false),
		newImageLabTool(f, NameImageWatermark, validateImageWatermark, runImageWatermark, false),
		newImageLabTool(f, NameImageMeme, validateImageMeme, runImageMeme, false),
		newImageLabTool(f, NameImageBlur, validateImageBlur, runImageBlur, false),
		newImageLabTool(f, NameImageAdjust, validateImageAdjust, runImageAdjust, false),
		newImageLabTool(f, NameImageUpscale, validateImageUpscale, runImageUpscale, false),
		newImageLabTool(f, NameImageRemoveBG, validateImageRemoveBG, runImageRemoveBG, true),
	}
}

type (
	imageLabRunner    func(src *image.NRGBA, raw json.RawMessage) (*image.NRGBA, imagelab.OutputFormat, int, error)
	imageLabValidator func(raw json.RawMessage) (json.RawMessage, error)
)

type imageLabTool struct {
	files      *files.Store
	name       string
	validate   imageLabValidator
	apply      imageLabRunner
	forceAlpha bool
}

func newImageLabTool(
	f *files.Store,
	name string,
	validate imageLabValidator,
	apply imageLabRunner,
	forceAlpha bool,
) *imageLabTool {
	return &imageLabTool{
		files:      f,
		name:       name,
		validate:   validate,
		apply:      apply,
		forceAlpha: forceAlpha,
	}
}

func (t *imageLabTool) Name() string         { return t.name }
func (*imageLabTool) Ability() string        { return abilities.ImageEdit }
func (*imageLabTool) Timeout() time.Duration { return 2 * time.Minute }
func (*imageLabTool) Accepted() []string     { return imagelab.AcceptedMIMEs() }
func (t *imageLabTool) ValidateOptions(raw json.RawMessage) (json.RawMessage, error) {
	return t.validate(raw)
}

func (t *imageLabTool) Run(ctx context.Context, w jobs.Work) (jobs.Outcome, error) {
	input, err := inputFile(ctx, t.files, w, t.name, t.Accepted())
	if err != nil {
		return jobs.Outcome{}, err
	}

	if err := w.Report(jobs.Step{Percent: 15, Phase: "reading"}); err != nil {
		return jobs.Outcome{}, err
	}

	local, err := localInput(ctx, t.files, w, input)
	if err != nil {
		return jobs.Outcome{}, err
	}

	src, srcFmt, err := imagelab.DecodeFile(local)
	if err != nil {
		return jobs.Outcome{}, classifyImageLab(err)
	}

	if err := w.Report(jobs.Step{Percent: 45, Phase: "processing"}); err != nil {
		return jobs.Outcome{}, err
	}

	dst, outFmt, quality, err := t.apply(src, w.Options)
	if err != nil {
		return jobs.Outcome{}, classifyImageLab(err)
	}

	if err := w.Report(jobs.Step{Percent: 80, Phase: "encoding"}); err != nil {
		return jobs.Outcome{}, err
	}

	outPath, outMIME, err := imagelab.EncodeFile(
		filepath.Join(w.Dir, "output"), dst, outFmt, srcFmt, quality, t.forceAlpha,
	)
	if err != nil {
		return jobs.Outcome{}, classifyImageLab(err)
	}

	return storeResult(ctx, t.files, w, input, outPath, outMIME)
}

func classifyImageLab(err error) error {
	switch {
	case errors.Is(err, imagelab.ErrTooLarge):
		return jobs.Refuse(jobs.InputTooLarge, err, err.Error(), err.Error())
	case errors.Is(err, imagelab.ErrInvalidCrop), errors.Is(err, imagelab.ErrInvalidOptions):
		return jobs.Refuse(jobs.UnsupportedInput, err, err.Error(), err.Error())
	default:
		return jobs.Fail(jobs.Internal, err, "the image edit failed")
	}
}

func normaliseImageLabOutputFormat(raw string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" || v == "same" {
		return "", nil
	}
	if v == "jpg" {
		v = "jpeg"
	}
	if v != "png" && v != "jpeg" {
		return "", z.FieldError("options.format", "Unknown output format. Use png, jpeg or leave empty.")
	}

	return v, nil
}

// --- 1. Image Resize ---

// ImageResizeOptions configures POST /api/v1/tools/image-resize.
type ImageResizeOptions struct {
	Width   int    `json:"width,omitempty"   validate:"min=0,max=20000" doc:"Target width in pixels."`
	Height  int    `json:"height,omitempty"  validate:"min=0,max=20000" doc:"Target height in pixels."`
	Percent int    `json:"percent,omitempty" validate:"min=0,max=400"   doc:"Resize percentage (1 to 400). Overrides width and height."`
	Mode    string `json:"mode,omitempty"    validate:"trim,max=16"     doc:"fit, fill or exact."`
	Upscale bool   `json:"upscale,omitempty"                            doc:"Allow enlarging images beyond their original dimensions."`
	Format  string `json:"format,omitempty"  validate:"trim,max=16"     doc:"Output format: empty keeps same, or png / jpeg."`
	Quality int    `json:"quality,omitempty" validate:"min=0,max=100"   doc:"JPEG quality (1 to 100)."`
}

// Normalise validates ImageResizeOptions.
func (in ImageResizeOptions) Normalise() (ImageResizeOptions, error) {
	in.Mode = strings.ToLower(strings.TrimSpace(in.Mode))
	if in.Mode == "" {
		in.Mode = "fit"
	}
	if !slices.Contains([]string{"fit", "fill", "exact"}, in.Mode) {
		return ImageResizeOptions{}, z.FieldError("options.mode", "Use fit, fill or exact.")
	}
	if in.Percent == 0 && in.Width == 0 && in.Height == 0 {
		return ImageResizeOptions{}, z.FieldError("options.width", "Set width, height or percent.")
	}
	if in.Mode == "fill" && in.Percent == 0 && (in.Width == 0 || in.Height == 0) {
		return ImageResizeOptions{}, z.FieldError("options.height", "Fill mode needs both width and height.")
	}
	fmtName, err := normaliseImageLabOutputFormat(in.Format)
	if err != nil {
		return ImageResizeOptions{}, err
	}
	in.Format = fmtName

	return in, nil
}

func validateImageResize(raw json.RawMessage) (json.RawMessage, error) {
	var in ImageResizeOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, z.FieldError("options", "The options are not a JSON object.")
		}
	}
	opts, err := in.Normalise()
	if err != nil {
		return nil, err
	}

	return json.Marshal(opts)
}

func runImageResize(src *image.NRGBA, raw json.RawMessage) (*image.NRGBA, imagelab.OutputFormat, int, error) {
	var opts ImageResizeOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &opts); err != nil {
			return nil, "", 0, err
		}
	}
	dst, err := imagelab.Resize(src, imagelab.ResizeOptions{
		Width: opts.Width, Height: opts.Height, Percent: opts.Percent, Mode: opts.Mode, Upscale: opts.Upscale,
	})

	return dst, imagelab.OutputFormat(opts.Format), opts.Quality, err
}

// --- 2. Image Crop ---

// ImageCropOptions configures POST /api/v1/tools/image-crop.
type ImageCropOptions struct {
	Aspect  string `json:"aspect,omitempty"  validate:"trim,max=16"     doc:"Aspect ratio preset (1:1, 16:9, 9:16, 4:3, 3:2, 4:5, 21:9)."`
	Gravity string `json:"gravity,omitempty" validate:"trim,max=16"     doc:"Anchor when using aspect: center, top, bottom, left or right."`
	Left    int    `json:"left,omitempty"    validate:"min=0,max=20000" doc:"Crop X offset in pixels."`
	Top     int    `json:"top,omitempty"     validate:"min=0,max=20000" doc:"Crop Y offset in pixels."`
	Width   int    `json:"width,omitempty"   validate:"min=0,max=20000" doc:"Crop width in pixels."`
	Height  int    `json:"height,omitempty"  validate:"min=0,max=20000" doc:"Crop height in pixels."`
	Format  string `json:"format,omitempty"  validate:"trim,max=16"     doc:"Output format: empty keeps same, or png / jpeg."`
}

// ImageCropAspects returns the accepted aspect presets.
func ImageCropAspects() []string {
	return []string{"1:1", "16:9", "9:16", "4:3", "3:2", "4:5", "21:9"}
}

// ImageCropGravities returns the accepted crop anchor positions.
func ImageCropGravities() []string {
	return []string{"center", "top", "bottom", "left", "right"}
}

// Normalise validates ImageCropOptions.
func (in ImageCropOptions) Normalise() (ImageCropOptions, error) {
	in.Aspect = strings.TrimSpace(in.Aspect)
	in.Gravity = strings.ToLower(strings.TrimSpace(in.Gravity))
	if in.Aspect != "" && !slices.Contains(ImageCropAspects(), in.Aspect) {
		return ImageCropOptions{}, z.FieldError("options.aspect",
			"Unknown aspect ratio. Use: "+strings.Join(ImageCropAspects(), ", ")+".")
	}
	if in.Gravity != "" && !slices.Contains(ImageCropGravities(), in.Gravity) {
		return ImageCropOptions{}, z.FieldError("options.gravity",
			"Unknown gravity. Use: "+strings.Join(ImageCropGravities(), ", ")+".")
	}
	if in.Aspect == "" && (in.Width <= 0 || in.Height <= 0) {
		return ImageCropOptions{}, z.FieldError("options.width", "Set an aspect preset or both width and height.")
	}
	fmtName, err := normaliseImageLabOutputFormat(in.Format)
	if err != nil {
		return ImageCropOptions{}, err
	}
	in.Format = fmtName

	return in, nil
}

func validateImageCrop(raw json.RawMessage) (json.RawMessage, error) {
	var in ImageCropOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, z.FieldError("options", "The options are not a JSON object.")
		}
	}
	opts, err := in.Normalise()
	if err != nil {
		return nil, err
	}

	return json.Marshal(opts)
}

func runImageCrop(src *image.NRGBA, raw json.RawMessage) (*image.NRGBA, imagelab.OutputFormat, int, error) {
	var opts ImageCropOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &opts); err != nil {
			return nil, "", 0, err
		}
	}
	dst, err := imagelab.Crop(src, imagelab.CropOptions{
		Left: opts.Left, Top: opts.Top, Width: opts.Width, Height: opts.Height,
		Aspect: opts.Aspect, Gravity: opts.Gravity,
	})

	return dst, imagelab.OutputFormat(opts.Format), 90, err
}

// --- 3. Image Rotate & Flip ---

// ImageRotateOptions configures POST /api/v1/tools/image-rotate.
type ImageRotateOptions struct {
	Degrees int    `json:"degrees,omitempty" doc:"Clockwise rotation in degrees: 0, 90, 180 or 270."`
	Flip    string `json:"flip,omitempty"    doc:"Optional mirror: horizontal, vertical or both."    validate:"trim,max=16"`
	Format  string `json:"format,omitempty"  doc:"Output format: empty keeps same, or png / jpeg."   validate:"trim,max=16"`
}

// Normalise validates ImageRotateOptions.
func (in ImageRotateOptions) Normalise() (ImageRotateOptions, error) {
	in.Flip = strings.ToLower(strings.TrimSpace(in.Flip))
	if in.Degrees != 0 && in.Degrees != 90 && in.Degrees != 180 && in.Degrees != 270 {
		return ImageRotateOptions{}, z.FieldError("options.degrees", "Use 0, 90, 180 or 270.")
	}
	if in.Flip != "" && !slices.Contains([]string{"horizontal", "vertical", "both"}, in.Flip) {
		return ImageRotateOptions{}, z.FieldError("options.flip", "Use horizontal, vertical or both.")
	}
	if in.Degrees == 0 && in.Flip == "" {
		in.Degrees = 90
	}
	fmtName, err := normaliseImageLabOutputFormat(in.Format)
	if err != nil {
		return ImageRotateOptions{}, err
	}
	in.Format = fmtName

	return in, nil
}

func validateImageRotate(raw json.RawMessage) (json.RawMessage, error) {
	var in ImageRotateOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, z.FieldError("options", "The options are not a JSON object.")
		}
	}
	opts, err := in.Normalise()
	if err != nil {
		return nil, err
	}

	return json.Marshal(opts)
}

func runImageRotate(src *image.NRGBA, raw json.RawMessage) (*image.NRGBA, imagelab.OutputFormat, int, error) {
	var opts ImageRotateOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &opts); err != nil {
			return nil, "", 0, err
		}
	}
	dst, err := imagelab.Rotate(src, imagelab.RotateOptions{Degrees: opts.Degrees, Flip: opts.Flip})

	return dst, imagelab.OutputFormat(opts.Format), 90, err
}

// --- 4. Image Watermark ---

// ImageWatermarkOptions configures POST /api/v1/tools/image-watermark.
type ImageWatermarkOptions struct {
	Text     string  `json:"text"               validate:"required,trim,max=120" doc:"Watermark text to stamp."`
	Position string  `json:"position,omitempty" validate:"trim,max=24"           doc:"bottom-right, bottom-left, top-right, top-left, center or tile."`
	Opacity  float64 `json:"opacity,omitempty"  validate:"min=0,max=1"           doc:"Opacity from 0.05 to 1.0 (default 0.45)."`
	Scale    int     `json:"scale,omitempty"    validate:"min=0,max=8"           doc:"Font size scale (1 to 8; 0 for automatic)."`
	Color    string  `json:"color,omitempty"    validate:"trim,max=16"           doc:"white, black, red, yellow, blue or #RRGGBB."`
}

// ImageWatermarkPositions returns supported watermark placements.
func ImageWatermarkPositions() []string {
	return []string{"bottom-right", "bottom-left", "top-right", "top-left", "center", "tile"}
}

// Normalise validates ImageWatermarkOptions.
func (in ImageWatermarkOptions) Normalise() (ImageWatermarkOptions, error) {
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" {
		return ImageWatermarkOptions{}, z.FieldError("options.text", "Watermark text is required.")
	}
	in.Position = strings.ToLower(strings.TrimSpace(in.Position))
	if in.Position == "" {
		in.Position = "bottom-right"
	}
	if !slices.Contains(ImageWatermarkPositions(), in.Position) {
		return ImageWatermarkOptions{}, z.FieldError("options.position",
			"Unknown position. Use: "+strings.Join(ImageWatermarkPositions(), ", ")+".")
	}
	if in.Opacity < 0 || in.Opacity > 1 {
		return ImageWatermarkOptions{}, z.FieldError("options.opacity", "Opacity must be between 0.05 and 1.0.")
	}

	return in, nil
}

func validateImageWatermark(raw json.RawMessage) (json.RawMessage, error) {
	var in ImageWatermarkOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, z.FieldError("options", "The options are not a JSON object.")
		}
	}
	opts, err := in.Normalise()
	if err != nil {
		return nil, err
	}

	return json.Marshal(opts)
}

func runImageWatermark(src *image.NRGBA, raw json.RawMessage) (*image.NRGBA, imagelab.OutputFormat, int, error) {
	var opts ImageWatermarkOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &opts); err != nil {
			return nil, "", 0, err
		}
	}
	dst, err := imagelab.Watermark(src, imagelab.WatermarkOptions{
		Text: opts.Text, Position: opts.Position, Opacity: opts.Opacity, Scale: opts.Scale, Color: opts.Color,
	})

	return dst, imagelab.FormatSame, 90, err
}

// --- 5. Image Meme Generator ---

// ImageMemeOptions configures POST /api/v1/tools/image-meme.
type ImageMemeOptions struct {
	TopText    string `json:"top_text,omitempty"    validate:"trim,max=140" doc:"Caption at the top of the image."`
	BottomText string `json:"bottom_text,omitempty" validate:"trim,max=140" doc:"Caption at the bottom of the image."`
	Scale      int    `json:"scale,omitempty"       validate:"min=0,max=8"  doc:"Text scale (1 to 8; 0 for automatic)."`
	Uppercase  bool   `json:"uppercase,omitempty"                           doc:"Convert captions to uppercase."`
}

// Normalise validates ImageMemeOptions.
func (in ImageMemeOptions) Normalise() (ImageMemeOptions, error) {
	in.TopText = strings.TrimSpace(in.TopText)
	in.BottomText = strings.TrimSpace(in.BottomText)
	if in.TopText == "" && in.BottomText == "" {
		return ImageMemeOptions{}, z.FieldError("options.top_text", "Enter top text, bottom text, or both.")
	}

	return in, nil
}

func validateImageMeme(raw json.RawMessage) (json.RawMessage, error) {
	var in ImageMemeOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, z.FieldError("options", "The options are not a JSON object.")
		}
	}
	opts, err := in.Normalise()
	if err != nil {
		return nil, err
	}

	return json.Marshal(opts)
}

func runImageMeme(src *image.NRGBA, raw json.RawMessage) (*image.NRGBA, imagelab.OutputFormat, int, error) {
	var opts ImageMemeOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &opts); err != nil {
			return nil, "", 0, err
		}
	}
	dst, err := imagelab.Meme(src, imagelab.MemeOptions{
		TopText: opts.TopText, BottomText: opts.BottomText, Scale: opts.Scale, Uppercase: opts.Uppercase,
	})

	return dst, imagelab.FormatSame, 90, err
}

// --- 6. Image Blur / Pixelate ---

// ImageBlurOptions configures POST /api/v1/tools/image-blur.
type ImageBlurOptions struct {
	Effect   string `json:"effect,omitempty"   validate:"trim,max=16"     doc:"blur or pixelate."`
	Strength int    `json:"strength,omitempty" validate:"min=0,max=50"    doc:"Blur radius or pixel block size (1 to 50, default 12)."`
	Left     int    `json:"left,omitempty"     validate:"min=0,max=20000" doc:"Optional region X offset in pixels."`
	Top      int    `json:"top,omitempty"      validate:"min=0,max=20000" doc:"Optional region Y offset in pixels."`
	Width    int    `json:"width,omitempty"    validate:"min=0,max=20000" doc:"Optional region width (0 blurs the whole image)."`
	Height   int    `json:"height,omitempty"   validate:"min=0,max=20000" doc:"Optional region height (0 blurs the whole image)."`
}

// Normalise validates ImageBlurOptions.
func (in ImageBlurOptions) Normalise() (ImageBlurOptions, error) {
	in.Effect = strings.ToLower(strings.TrimSpace(in.Effect))
	if in.Effect == "" {
		in.Effect = "blur"
	}
	if in.Effect != "blur" && in.Effect != "pixelate" {
		return ImageBlurOptions{}, z.FieldError("options.effect", "Use blur or pixelate.")
	}
	if (in.Width > 0) != (in.Height > 0) {
		return ImageBlurOptions{}, z.FieldError("options.width", "Set both width and height to blur a region.")
	}

	return in, nil
}

func validateImageBlur(raw json.RawMessage) (json.RawMessage, error) {
	var in ImageBlurOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, z.FieldError("options", "The options are not a JSON object.")
		}
	}
	opts, err := in.Normalise()
	if err != nil {
		return nil, err
	}

	return json.Marshal(opts)
}

func runImageBlur(src *image.NRGBA, raw json.RawMessage) (*image.NRGBA, imagelab.OutputFormat, int, error) {
	var opts ImageBlurOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &opts); err != nil {
			return nil, "", 0, err
		}
	}
	dst, err := imagelab.Blur(src, imagelab.BlurOptions{
		Effect: opts.Effect, Strength: opts.Strength,
		Left: opts.Left, Top: opts.Top, Width: opts.Width, Height: opts.Height,
	})

	return dst, imagelab.FormatSame, 90, err
}

// --- 7. Image Photo Editor / Adjust ---

// ImageAdjustOptions configures POST /api/v1/tools/image-adjust.
type ImageAdjustOptions struct {
	Filter      string `json:"filter,omitempty"       validate:"trim,max=16"      doc:"none, grayscale, sepia, invert, warm, cool or vintage."`
	Brightness  int    `json:"brightness,omitempty"   validate:"min=-100,max=100" doc:"Brightness shift (-100 to 100)."`
	Contrast    int    `json:"contrast,omitempty"     validate:"min=-100,max=100" doc:"Contrast shift (-100 to 100)."`
	Saturation  int    `json:"saturation,omitempty"   validate:"min=-100,max=100" doc:"Saturation shift (-100 to 100)."`
	Sharpen     int    `json:"sharpen,omitempty"      validate:"min=0,max=100"    doc:"Edge sharpening strength (0 to 100)."`
	BorderPx    int    `json:"border_px,omitempty"    validate:"min=0,max=200"    doc:"Optional frame width in pixels (0 to 200)."`
	BorderColor string `json:"border_color,omitempty" validate:"trim,max=16"      doc:"Border colour: white, black, gray or #RRGGBB."`
}

// ImageAdjustFilters returns supported photo filter presets.
func ImageAdjustFilters() []string {
	return []string{"none", "grayscale", "sepia", "invert", "warm", "cool", "vintage"}
}

// Normalise validates ImageAdjustOptions.
func (in ImageAdjustOptions) Normalise() (ImageAdjustOptions, error) {
	in.Filter = strings.ToLower(strings.TrimSpace(in.Filter))
	if in.Filter == "" {
		in.Filter = "none"
	}
	if !slices.Contains(ImageAdjustFilters(), in.Filter) {
		return ImageAdjustOptions{}, z.FieldError("options.filter",
			"Unknown filter. Use: "+strings.Join(ImageAdjustFilters(), ", ")+".")
	}

	return in, nil
}

func validateImageAdjust(raw json.RawMessage) (json.RawMessage, error) {
	var in ImageAdjustOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, z.FieldError("options", "The options are not a JSON object.")
		}
	}
	opts, err := in.Normalise()
	if err != nil {
		return nil, err
	}

	return json.Marshal(opts)
}

func runImageAdjust(src *image.NRGBA, raw json.RawMessage) (*image.NRGBA, imagelab.OutputFormat, int, error) {
	var opts ImageAdjustOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &opts); err != nil {
			return nil, "", 0, err
		}
	}
	dst, err := imagelab.Adjust(src, imagelab.AdjustOptions{
		Filter: opts.Filter, Brightness: opts.Brightness, Contrast: opts.Contrast,
		Saturation: opts.Saturation, Sharpen: opts.Sharpen,
		BorderPx: opts.BorderPx, BorderColor: opts.BorderColor,
	})

	return dst, imagelab.FormatSame, 90, err
}

// --- 8. Image Upscale ---

// ImageUpscaleOptions configures POST /api/v1/tools/image-upscale.
type ImageUpscaleOptions struct {
	Scale   int    `json:"scale,omitempty"   validate:"min=0,max=4"   doc:"Upscale factor: 2, 3 or 4 (default 2)."`
	Sharpen int    `json:"sharpen,omitempty" validate:"min=0,max=100" doc:"Post-upscale detail sharpening (0 to 100, default 35)."`
	Format  string `json:"format,omitempty"  validate:"trim,max=16"   doc:"Output format: empty keeps same, or png / jpeg."`
}

// Normalise validates ImageUpscaleOptions.
func (in ImageUpscaleOptions) Normalise() (ImageUpscaleOptions, error) {
	if in.Scale == 0 {
		in.Scale = 2
	}
	if in.Scale < 2 || in.Scale > 4 {
		return ImageUpscaleOptions{}, z.FieldError("options.scale", "Scale must be 2, 3 or 4.")
	}
	fmtName, err := normaliseImageLabOutputFormat(in.Format)
	if err != nil {
		return ImageUpscaleOptions{}, err
	}
	in.Format = fmtName

	return in, nil
}

func validateImageUpscale(raw json.RawMessage) (json.RawMessage, error) {
	var in ImageUpscaleOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, z.FieldError("options", "The options are not a JSON object.")
		}
	}
	opts, err := in.Normalise()
	if err != nil {
		return nil, err
	}

	return json.Marshal(opts)
}

func runImageUpscale(src *image.NRGBA, raw json.RawMessage) (*image.NRGBA, imagelab.OutputFormat, int, error) {
	var opts ImageUpscaleOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &opts); err != nil {
			return nil, "", 0, err
		}
	}
	sharpen := opts.Sharpen
	if sharpen == 0 {
		sharpen = 35
	}
	dst, err := imagelab.Upscale(src, imagelab.UpscaleOptions{Scale: opts.Scale, Sharpen: sharpen})

	return dst, imagelab.OutputFormat(opts.Format), 92, err
}

// --- 9. Image Remove Background ---

// ImageRemoveBGOptions configures POST /api/v1/tools/image-remove-bg.
type ImageRemoveBGOptions struct {
	Tolerance int    `json:"tolerance,omitempty" validate:"min=0,max=100" doc:"Colour distance tolerance (1 to 100, default 24)."`
	Mode      string `json:"mode,omitempty"      validate:"trim,max=16"   doc:"edges (flood-fill from borders) or global."`
	Color     string `json:"color,omitempty"     validate:"trim,max=16"   doc:"auto (corner-sampled), named colour or #RRGGBB."`
	Feather   int    `json:"feather,omitempty"   validate:"min=0,max=10"  doc:"Soft edge feathering (0 to 10, default 2)."`
}

// Normalise validates ImageRemoveBGOptions.
func (in ImageRemoveBGOptions) Normalise() (ImageRemoveBGOptions, error) {
	in.Mode = strings.ToLower(strings.TrimSpace(in.Mode))
	if in.Mode == "" {
		in.Mode = "edges"
	}
	if in.Mode != "edges" && in.Mode != "global" {
		return ImageRemoveBGOptions{}, z.FieldError("options.mode", "Use edges or global.")
	}
	if in.Tolerance < 0 || in.Tolerance > 100 {
		return ImageRemoveBGOptions{}, z.FieldError("options.tolerance", "Tolerance must be between 1 and 100.")
	}

	return in, nil
}

func validateImageRemoveBG(raw json.RawMessage) (json.RawMessage, error) {
	var in ImageRemoveBGOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, z.FieldError("options", "The options are not a JSON object.")
		}
	}
	opts, err := in.Normalise()
	if err != nil {
		return nil, err
	}

	return json.Marshal(opts)
}

func runImageRemoveBG(src *image.NRGBA, raw json.RawMessage) (*image.NRGBA, imagelab.OutputFormat, int, error) {
	var opts ImageRemoveBGOptions
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &opts); err != nil {
			return nil, "", 0, err
		}
	}
	dst, err := imagelab.RemoveBG(src, imagelab.RemoveBGOptions{
		Tolerance: opts.Tolerance, Mode: opts.Mode, Color: opts.Color, Feather: opts.Feather,
	})

	return dst, imagelab.FormatPNG, 0, err
}

// ensure fmt stays referenced if future edits adjust helpers.
var _ = fmt.Sprintf
