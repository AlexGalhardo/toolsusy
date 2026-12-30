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

				api.Register(p, "POST /tools/image-resize", api.Op{
					Name:        "tools.image-resize",
					Summary:     "Resize an image by pixels or percentage",
					Description: "Scales an image using high-quality Catmull-Rom interpolation in fit, fill or exact mode.",
					Tags:        []string{tagMedia},
					Security:    []string{SchemeBearer},
				}, h.ImageResize).Use(submit)

				api.Register(p, "POST /tools/image-crop", api.Op{
					Name:        "tools.image-crop",
					Summary:     "Crop an image by coordinates or aspect ratio",
					Description: "Extracts an exact pixel rectangle or centres a preset aspect ratio (1:1, 16:9, 4:3, etc.).",
					Tags:        []string{tagMedia},
					Security:    []string{SchemeBearer},
				}, h.ImageCrop).Use(submit)

				api.Register(p, "POST /tools/image-rotate", api.Op{
					Name:        "tools.image-rotate",
					Summary:     "Rotate and flip an image",
					Description: "Applies lossless 90/180/270 degree rotation and horizontal or vertical mirroring.",
					Tags:        []string{tagMedia},
					Security:    []string{SchemeBearer},
				}, h.ImageRotate).Use(submit)

				api.Register(p, "POST /tools/image-watermark", api.Op{
					Name:        "tools.image-watermark",
					Summary:     "Stamp a text watermark onto an image",
					Description: "Overlays semi-transparent text in a corner, centre or tiled pattern.",
					Tags:        []string{tagMedia},
					Security:    []string{SchemeBearer},
				}, h.ImageWatermark).Use(submit)

				api.Register(p, "POST /tools/image-meme", api.Op{
					Name:        "tools.image-meme",
					Summary:     "Add top and bottom meme captions to an image",
					Description: "Renders bold outlined white captions at the top and bottom with automatic wrapping.",
					Tags:        []string{tagMedia},
					Security:    []string{SchemeBearer},
				}, h.ImageMeme).Use(submit)

				api.Register(p, "POST /tools/image-blur", api.Op{
					Name:        "tools.image-blur",
					Summary:     "Blur or pixelate an image or region",
					Description: "Redacts sensitive areas or whole images with Gaussian-like box blur or mosaic pixelation.",
					Tags:        []string{tagMedia},
					Security:    []string{SchemeBearer},
				}, h.ImageBlur).Use(submit)

				api.Register(p, "POST /tools/image-adjust", api.Op{
					Name:        "tools.image-adjust",
					Summary:     "Apply photo filters, tone adjustments and frames",
					Description: "Adjusts brightness, contrast, saturation, sharpening, preset filters and border frames.",
					Tags:        []string{tagMedia},
					Security:    []string{SchemeBearer},
				}, h.ImageAdjust).Use(submit)

				api.Register(p, "POST /tools/image-upscale", api.Op{
					Name:        "tools.image-upscale",
					Summary:     "Upscale an image 2x, 3x or 4x",
					Description: "Enlarges an image with Catmull-Rom interpolation and optional unsharp detail enhancement.",
					Tags:        []string{tagMedia},
					Security:    []string{SchemeBearer},
				}, h.ImageUpscale).Use(submit)

				api.Register(p, "POST /tools/image-remove-bg", api.Op{
					Name:        "tools.image-remove-bg",
					Summary:     "Remove a uniform background to transparent PNG",
					Description: "Samples background colour (or uses an explicit hex colour) and removes it via border flood-fill or globally with edge feathering.",
					Tags:        []string{tagMedia},
					Security:    []string{SchemeBearer},
				}, h.ImageRemoveBG).Use(submit)
			})
		}).Name("api.v1.")

		return nil
	}
}
