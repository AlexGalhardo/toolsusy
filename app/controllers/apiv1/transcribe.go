package apiv1

import (
	"encoding/json"

	"github.com/AlexGalhardo/vukem/web"

	"github.com/AlexGalhardo/transylo/app/tools"
	"github.com/AlexGalhardo/transylo/internal/audio"
)

// TranscriptionCapabilities is what this server can transcribe with.
type TranscriptionCapabilities struct {
	// Available is false on a server without the speech engine or a model.
	Available bool `json:"available" doc:"Whether this server can transcribe. False without the speech engine or an installed model."`
	// Models are the installed speech models, smallest first.
	Models []string `json:"models" doc:"The installed speech models, smallest first. Any of them may be sent as options.model."`
	// DefaultModel is used when a request names none.
	DefaultModel string `json:"default_model" doc:"The model used when options.model is empty."`
	// Formats are the files a transcription can write.
	Formats []string `json:"formats" doc:"The files a transcription can write."`
	// Readable is the media types that may be submitted.
	Readable []string `json:"readable" doc:"The media types this server transcribes."`
	// MaxSeconds is the longest recording accepted.
	MaxSeconds float64 `json:"max_seconds" doc:"The longest recording this server transcribes, in seconds."`
}

// SubmitTranscribe is the body of POST /api/v1/tools/transcribe.
type SubmitTranscribe struct {
	FileID         string `json:"file_id"         validate:"required,trim" doc:"The id of an upload of yours, from the resumable upload endpoint."`
	IdempotencyKey string `json:"idempotency_key" validate:"trim,max=128"  doc:"Repeat a submission safely: the same key returns the same conversion."`
	// Options are all optional.
	Options tools.TranscribeOptions `json:"options" doc:"How to transcribe. Every field is optional."`
}

// Transcribe submits a transcription: POST /api/v1/tools/transcribe.
func (h *Media) Transcribe(c *web.Ctx, in SubmitTranscribe) (ConversionView, error) {
	// The tool validates on submission, against the models it has then.
	encoded, err := json.Marshal(in.Options)
	if err != nil {
		return ConversionView{}, err
	}

	return h.submit(c, submission{
		Tool:           tools.NameTranscribe,
		FileID:         in.FileID,
		IdempotencyKey: in.IdempotencyKey,
		Options:        encoded,
	})
}

// speechTool is what the capabilities are read from.
type speechTool interface {
	Models() (installed []string, preferred string, err error)
}

// TranscriptionCapabilities answers GET /api/v1/tools/transcribe/models.
func (h *Media) TranscriptionCapabilities(_ *web.Ctx, _ struct{}) (TranscriptionCapabilities, error) {
	out := TranscriptionCapabilities{
		Models:     []string{},
		Formats:    tools.TranscribeFormats(),
		Readable:   audio.MIMETypes(),
		MaxSeconds: tools.TranscribeMaxDuration.Seconds(),
	}

	tool, ok := h.pipe.Tool(tools.NameTranscribe)
	if !ok {
		return out, nil
	}

	speech, ok := tool.(speechTool)
	if !ok {
		return out, nil
	}

	installed, preferred, err := speech.Models()
	if err != nil {
		return TranscriptionCapabilities{}, err
	}

	if len(installed) > 0 {
		out.Available, out.Models, out.DefaultModel = true, installed, preferred
	}

	return out, nil
}
