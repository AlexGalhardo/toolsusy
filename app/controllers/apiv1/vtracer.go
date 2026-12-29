package apiv1

import (
	"encoding/json"

	"github.com/AlexGalhardo/vukem/web"

	"github.com/AlexGalhardo/transylo/app/tools"
)

// SubmitImageVectorize is the body of POST /api/v1/tools/image-vectorize.
type SubmitImageVectorize struct {
	FileID         string                  `json:"file_id"         validate:"required,trim" doc:"The id of an upload of yours, from the resumable upload endpoint."`
	IdempotencyKey string                  `json:"idempotency_key" validate:"trim,max=128"  doc:"Repeat a submission safely: the same key returns the same conversion."`
	Options        tools.ImageToSVGOptions `json:"options"                                  doc:"Vectorization options. Every field is optional."`
}

// ImageVectorize submits a colour image vectorization: POST /api/v1/tools/image-vectorize.
func (h *Media) ImageVectorize(c *web.Ctx, in SubmitImageVectorize) (ConversionView, error) {
	norm, err := in.Options.Normalise()
	if err != nil {
		return ConversionView{}, err
	}

	encoded, err := json.Marshal(norm)
	if err != nil {
		return ConversionView{}, err
	}

	return h.submit(c, submission{
		Tool:           tools.NameImageVectorize,
		FileID:         in.FileID,
		IdempotencyKey: in.IdempotencyKey,
		Options:        encoded,
	})
}
