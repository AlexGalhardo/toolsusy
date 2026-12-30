package apiv1

import (
	"encoding/json"

	"github.com/AlexGalhardo/vukem/web"

	"github.com/AlexGalhardo/toolsusy/app/tools"
)

// SubmitImageResize is the body of POST /api/v1/tools/image-resize.
type SubmitImageResize struct {
	FileID         string                   `json:"file_id"         validate:"required,trim" doc:"The id of an upload of yours, from the resumable upload endpoint."`
	IdempotencyKey string                   `json:"idempotency_key" validate:"trim,max=128"  doc:"Repeat a submission safely: the same key returns the same conversion."`
	Options        tools.ImageResizeOptions `json:"options"                                  doc:"Target dimensions or percentage."`
}

// ImageResize submits an image resize: POST /api/v1/tools/image-resize.
func (h *Media) ImageResize(c *web.Ctx, in SubmitImageResize) (ConversionView, error) {
	opts, err := in.Options.Normalise()
	if err != nil {
		return ConversionView{}, err
	}

	return h.submitImageLab(c, tools.NameImageResize, in.FileID, in.IdempotencyKey, opts)
}

// SubmitImageCrop is the body of POST /api/v1/tools/image-crop.
type SubmitImageCrop struct {
	FileID         string                 `json:"file_id"         validate:"required,trim" doc:"The id of an upload of yours, from the resumable upload endpoint."`
	IdempotencyKey string                 `json:"idempotency_key" validate:"trim,max=128"  doc:"Repeat a submission safely: the same key returns the same conversion."`
	Options        tools.ImageCropOptions `json:"options"                                  doc:"Crop rectangle or aspect ratio preset."`
}

// ImageCrop submits an image crop: POST /api/v1/tools/image-crop.
func (h *Media) ImageCrop(c *web.Ctx, in SubmitImageCrop) (ConversionView, error) {
	opts, err := in.Options.Normalise()
	if err != nil {
		return ConversionView{}, err
	}

	return h.submitImageLab(c, tools.NameImageCrop, in.FileID, in.IdempotencyKey, opts)
}

// SubmitImageRotate is the body of POST /api/v1/tools/image-rotate.
type SubmitImageRotate struct {
	FileID         string                   `json:"file_id"         validate:"required,trim" doc:"The id of an upload of yours, from the resumable upload endpoint."`
	IdempotencyKey string                   `json:"idempotency_key" validate:"trim,max=128"  doc:"Repeat a submission safely: the same key returns the same conversion."`
	Options        tools.ImageRotateOptions `json:"options"                                  doc:"Rotation degrees and optional flip."`
}

// ImageRotate submits an image rotation/flip: POST /api/v1/tools/image-rotate.
func (h *Media) ImageRotate(c *web.Ctx, in SubmitImageRotate) (ConversionView, error) {
	opts, err := in.Options.Normalise()
	if err != nil {
		return ConversionView{}, err
	}

	return h.submitImageLab(c, tools.NameImageRotate, in.FileID, in.IdempotencyKey, opts)
}

// SubmitImageWatermark is the body of POST /api/v1/tools/image-watermark.
type SubmitImageWatermark struct {
	FileID         string                      `json:"file_id"         validate:"required,trim" doc:"The id of an upload of yours, from the resumable upload endpoint."`
	IdempotencyKey string                      `json:"idempotency_key" validate:"trim,max=128"  doc:"Repeat a submission safely: the same key returns the same conversion."`
	Options        tools.ImageWatermarkOptions `json:"options"                                  doc:"Text watermark styling and placement."`
}

// ImageWatermark submits an image watermark: POST /api/v1/tools/image-watermark.
func (h *Media) ImageWatermark(c *web.Ctx, in SubmitImageWatermark) (ConversionView, error) {
	opts, err := in.Options.Normalise()
	if err != nil {
		return ConversionView{}, err
	}

	return h.submitImageLab(c, tools.NameImageWatermark, in.FileID, in.IdempotencyKey, opts)
}

// SubmitImageMeme is the body of POST /api/v1/tools/image-meme.
type SubmitImageMeme struct {
	FileID         string                 `json:"file_id"         validate:"required,trim" doc:"The id of an upload of yours, from the resumable upload endpoint."`
	IdempotencyKey string                 `json:"idempotency_key" validate:"trim,max=128"  doc:"Repeat a submission safely: the same key returns the same conversion."`
	Options        tools.ImageMemeOptions `json:"options"                                  doc:"Top and bottom meme captions."`
}

// ImageMeme submits a meme image: POST /api/v1/tools/image-meme.
func (h *Media) ImageMeme(c *web.Ctx, in SubmitImageMeme) (ConversionView, error) {
	opts, err := in.Options.Normalise()
	if err != nil {
		return ConversionView{}, err
	}

	return h.submitImageLab(c, tools.NameImageMeme, in.FileID, in.IdempotencyKey, opts)
}

// SubmitImageBlur is the body of POST /api/v1/tools/image-blur.
type SubmitImageBlur struct {
	FileID         string                 `json:"file_id"         validate:"required,trim" doc:"The id of an upload of yours, from the resumable upload endpoint."`
	IdempotencyKey string                 `json:"idempotency_key" validate:"trim,max=128"  doc:"Repeat a submission safely: the same key returns the same conversion."`
	Options        tools.ImageBlurOptions `json:"options"                                  doc:"Blur or pixelate settings and optional region."`
}

// ImageBlur submits a blur/pixelate edit: POST /api/v1/tools/image-blur.
func (h *Media) ImageBlur(c *web.Ctx, in SubmitImageBlur) (ConversionView, error) {
	opts, err := in.Options.Normalise()
	if err != nil {
		return ConversionView{}, err
	}

	return h.submitImageLab(c, tools.NameImageBlur, in.FileID, in.IdempotencyKey, opts)
}

// SubmitImageAdjust is the body of POST /api/v1/tools/image-adjust.
type SubmitImageAdjust struct {
	FileID         string                   `json:"file_id"         validate:"required,trim" doc:"The id of an upload of yours, from the resumable upload endpoint."`
	IdempotencyKey string                   `json:"idempotency_key" validate:"trim,max=128"  doc:"Repeat a submission safely: the same key returns the same conversion."`
	Options        tools.ImageAdjustOptions `json:"options"                                  doc:"Filters, tone adjustments and border frame."`
}

// ImageAdjust submits photo filters and adjustments: POST /api/v1/tools/image-adjust.
func (h *Media) ImageAdjust(c *web.Ctx, in SubmitImageAdjust) (ConversionView, error) {
	opts, err := in.Options.Normalise()
	if err != nil {
		return ConversionView{}, err
	}

	return h.submitImageLab(c, tools.NameImageAdjust, in.FileID, in.IdempotencyKey, opts)
}

// SubmitImageUpscale is the body of POST /api/v1/tools/image-upscale.
type SubmitImageUpscale struct {
	FileID         string                    `json:"file_id"         validate:"required,trim" doc:"The id of an upload of yours, from the resumable upload endpoint."`
	IdempotencyKey string                    `json:"idempotency_key" validate:"trim,max=128"  doc:"Repeat a submission safely: the same key returns the same conversion."`
	Options        tools.ImageUpscaleOptions `json:"options"                                  doc:"Upscale factor and sharpening."`
}

// ImageUpscale submits an image upscale: POST /api/v1/tools/image-upscale.
func (h *Media) ImageUpscale(c *web.Ctx, in SubmitImageUpscale) (ConversionView, error) {
	opts, err := in.Options.Normalise()
	if err != nil {
		return ConversionView{}, err
	}

	return h.submitImageLab(c, tools.NameImageUpscale, in.FileID, in.IdempotencyKey, opts)
}

// SubmitImageRemoveBG is the body of POST /api/v1/tools/image-remove-bg.
type SubmitImageRemoveBG struct {
	FileID         string                     `json:"file_id"         validate:"required,trim" doc:"The id of an upload of yours, from the resumable upload endpoint."`
	IdempotencyKey string                     `json:"idempotency_key" validate:"trim,max=128"  doc:"Repeat a submission safely: the same key returns the same conversion."`
	Options        tools.ImageRemoveBGOptions `json:"options"                                  doc:"Background removal tolerance and colour."`
}

// ImageRemoveBG submits background removal: POST /api/v1/tools/image-remove-bg.
func (h *Media) ImageRemoveBG(c *web.Ctx, in SubmitImageRemoveBG) (ConversionView, error) {
	opts, err := in.Options.Normalise()
	if err != nil {
		return ConversionView{}, err
	}

	return h.submitImageLab(c, tools.NameImageRemoveBG, in.FileID, in.IdempotencyKey, opts)
}

func (h *Media) submitImageLab(
	c *web.Ctx,
	toolName, fileID, idempotencyKey string,
	opts any,
) (ConversionView, error) {
	encoded, err := json.Marshal(opts)
	if err != nil {
		return ConversionView{}, err
	}

	return h.submit(c, submission{
		Tool:           toolName,
		FileID:         fileID,
		IdempotencyKey: idempotencyKey,
		Options:        encoded,
	})
}
