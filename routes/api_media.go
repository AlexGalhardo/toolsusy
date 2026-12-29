package routes

import (
	"time"

	vukem "github.com/AlexGalhardo/vukem"
	"github.com/AlexGalhardo/vukem/api"
	"github.com/AlexGalhardo/vukem/auth"
	"github.com/AlexGalhardo/vukem/middleware"
	"github.com/AlexGalhardo/vukem/ratelimit"
	"github.com/AlexGalhardo/vukem/router"

	"github.com/AlexGalhardo/toolsusy/app/accounts"
	"github.com/AlexGalhardo/toolsusy/app/controllers/apiv1"
	"github.com/AlexGalhardo/toolsusy/app/services"
	"github.com/AlexGalhardo/toolsusy/internal/httpx"
)

// tagMedia is the OpenAPI tag for the image, video and audio operations.
const tagMedia = "Media"

// Media registers the image, video and audio routes.
//
// They are a separate file from Conversions, not because the shape differs
// but because this domain is built in parallel with three others: a single
// route file would make every tool a merge conflict with every other tool
// being added at the same time.
//
// The capability routes are the reason this file reaches for the engines at
// all. Format support has to be surfaced by the API rather than hard-coded in
// the frontend, which means something must probe what the engines can do, and
// the right place to do it once is here, at boot.
func Media(c *services.Conversions) func(r *router.Router, app *vukem.App) error {
	return func(r *router.Router, app *vukem.App) error {
		if err := c.Resolve(app); err != nil {
			return err
		}

		acc, err := accounts.New(app)
		if err != nil {
			return err
		}

		limiters, err := app.RateLimiters()
		if err != nil {
			return err
		}

		media := c.Media()

		h := apiv1.NewMedia(
			apiv1.NewConversions(c.Pipeline(), c.Store(), c.Files(), c.Quota(), c.Hub()),
			media,
		)

		perIP := ratelimit.Middleware(limiters("api.ip", 120, time.Minute), ratelimit.ByIP)
		perToken := ratelimit.Middleware(limiters("api.token", 60, time.Minute), ratelimit.ByToken)
		// Starting work is limited harder than reading about it: a
		// conversion costs CPU, and the quota is the budget rather than the
		// brake.
		submit := ratelimit.Middleware(limiters("api.submit", 30, time.Minute), ratelimit.ByToken)

		r.Group("/api/v1", func(g *router.Group) {
			g.Use(middleware.JSONOnly(), httpx.AcceptAPIKeyHeader, perIP)

			// The capability routes are public, like the catalogue: a client
			// should be able to learn what this server can convert before it
			// has a key, and nothing here reveals anything about an account.
			api.Register(g, "GET /tools/image-convert/formats", api.Op{
				Name:    "tools.image-convert.formats",
				Summary: "List the image formats this server can read and write",
				Description: "Probed from the engine at boot rather than declared. A format whose " +
					"encoder is not in this build is reported as unwritable, so a client never " +
					"offers a conversion that would be refused.",
				Tags: []string{tagMedia},
			}, h.ImageCapabilities)

			api.Register(g, "GET /tools/video-convert/capabilities", api.Op{
				Name:    "tools.video-convert.capabilities",
				Summary: "List the containers and codecs this server can produce",
				Description: "H.264 and H.265 come from x264 and x265, which are GPL-only, so an " +
					"ffmpeg built without GPL support has neither. gpl_build says which build " +
					"this is, and codecs lists what can actually be encoded.",
				Tags: []string{tagMedia},
			}, h.VideoCapabilities)

			api.Register(g, "GET /tools/audio-convert/formats", api.Op{
				Name:        "tools.audio-convert.formats",
				Summary:     "List the audio formats this server can write",
				Description: "With whether each one takes a bit rate: FLAC and WAV are lossless and refuse one.",
				Tags:        []string{tagMedia},
			}, h.AudioCapabilities)

			api.Register(g, "GET /tools/transcribe/models", api.Op{
				Name:    "tools.transcribe.models",
				Summary: "List the speech models this server can transcribe with",
				Description: "With the output formats, the media types accepted and the longest " +
					"recording. available is false on a server without the speech engine or a model.",
				Tags: []string{tagMedia},
			}, h.TranscriptionCapabilities)

			g.Group("", func(p *router.Group) {
				// Session first, key second, and the order is load-bearing: Required stops
				// at the first guard whose failure is not "unauthenticated", so
				// putting the token guard first made a cookie-only request 401
				// before the session guard ever ran. routes/uploads.go already had
				// the working order, which is why uploading a file worked from the
				// browser while every tool submit that followed answered 401.
				//
				// requireAbility expects both: a session has no abilities and is
				// allowed everything its owner is, a key only what it was minted
				// with.
				p.Use(auth.Required(acc.Web, acc.API), perToken)

				// One route per tool, so the OpenAPI document describes each
				// tool's options exactly instead of saying "an object".
				api.Register(p, "POST /tools/image-convert", api.Op{
					Name:    "tools.image-convert",
					Summary: "Convert, resize, crop, rotate or flip an image",
					Description: "One libvips pass does all of it: a resize is a re-encode with a " +
						"target size, and the orientation and colour handling happen on the same " +
						"pass. EXIF is removed unless you ask for it, because a photograph's EXIF " +
						"often carries GPS coordinates and a device serial number.",
					Tags:     []string{tagMedia},
					Security: []string{SchemeBearer},
				}, h.ImageConvert).Use(submit)

				api.Register(p, "POST /tools/image-compress", api.Op{
					Name:    "tools.image-compress",
					Summary: "Make an image smaller without changing what it is",
					Description: "The format never changes; image-convert is what changes a " +
						"format. Each mode runs every encoder setting worth trying and keeps " +
						"the smallest file, so a lossy compression can legitimately come back " +
						"lossless when that was smaller. A file this encoder cannot beat is " +
						"returned unchanged with the fact stated, rather than re-encoded into " +
						"something larger. PNG and GIF compress losslessly by default, JPEG and " +
						"WebP lossily; lossless is refused for JPEG, because libvips has no " +
						"lossless JPEG re-encode and jpegtran is not in this image. Metadata is " +
						"always removed.",
					Tags:     []string{tagMedia},
					Security: []string{SchemeBearer},
				}, h.ImageCompress).Use(submit)

				api.Register(p, "POST /tools/image-vectorize", api.Op{
					Name:    "tools.image-vectorize",
					Summary: "Vectorize a colour raster image into SVG with vtracer",
					Description: "Traces photos, logos and illustrations into colour SVG vector " +
						"paths using vtracer. Every option is optional; choose a preset (poster, " +
						"photo or bw) or fine-tune curve mode, colour precision and speckle filtering.",
					Tags:     []string{tagMedia},
					Security: []string{SchemeBearer},
				}, h.ImageVectorize).Use(submit)

				api.Register(p, "POST /tools/video-convert", api.Op{
					Name:    "tools.video-convert",
					Summary: "Convert a video between containers and codecs",
					Description: "Progress is reported on the conversion's event stream. A codec " +
						"the container cannot carry usefully, or that this build cannot encode, " +
						"is refused here rather than by the engine a minute later.",
					Tags:     []string{tagMedia},
					Security: []string{SchemeBearer},
				}, h.VideoConvert).Use(submit)

				api.Register(p, "POST /tools/video-to-gif", api.Op{
					Name:    "tools.video-to-gif",
					Summary: "Turn part of a video into an animated GIF",
					Description: "Two passes: a palette is computed from the frames in the clip and " +
						"the frames are then mapped onto it, which is the difference between a GIF " +
						"that looks like the video and one that bands. Capped at 15 seconds, " +
						"because a GIF's size grows linearly with its duration.",
					Tags:     []string{tagMedia},
					Security: []string{SchemeBearer},
				}, h.VideoToGIF).Use(submit)

				api.Register(p, "POST /tools/audio-convert", api.Op{
					Name:    "tools.audio-convert",
					Summary: "Convert audio, or extract a video's soundtrack",
					Description: "The same operation either way: a video input has its picture " +
						"dropped and its audio encoded. Loudness normalisation aims at -16 LUFS, " +
						"the figure streaming platforms use, and the two-pass form measures the " +
						"whole recording first so it actually hits the target.",
					Tags:     []string{tagMedia},
					Security: []string{SchemeBearer},
				}, h.AudioConvert).Use(submit)

				api.Register(p, "POST /tools/transcribe", api.Op{
					Name:    "tools.transcribe",
					Summary: "Transcribe an audio or video file to TXT, SRT and VTT",
					Description: "Speech is recognised on this server with whisper.cpp; the file is " +
						"not sent to anybody else. Progress advances as each five minutes of audio " +
						"are done, and the result is one file per format asked for. A server with no " +
						"speech model answers 503.",
					Tags:     []string{tagMedia},
					Security: []string{SchemeBearer},
				}, h.Transcribe).Use(submit)
			})
		}).Name("api.v1.")

		return nil
	}
}
