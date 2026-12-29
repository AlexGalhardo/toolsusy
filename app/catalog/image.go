package catalog

// imageCatalog holds the raster image conversion, compression and vectorization
// tools.
var imageCatalog = []Tool{
	{
		Name:     "image-convert",
		Title:    "Convert an image",
		Summary:  "Between PNG, JPEG, WebP, AVIF and more, with control over quality and whether transparency is kept.",
		In:       []string{"PNG", "JPEG", "WebP", "AVIF", "GIF", "TIFF", "BMP", "SVG"},
		Out:      []string{"PNG", "JPEG", "WebP", "AVIF"},
		Group:    GroupImages,
		Icon:     "image",
		Status:   Live,
		Keywords: []string{"png", "jpg", "jpeg", "webp", "avif", "heic", "resize", "svg to png", "rasterize"},
	},
	{
		Name:     "image-compress",
		Title:    "Compress an image",
		Summary:  "Makes an image smaller without a visible difference, and reports exactly how much was saved.",
		In:       []string{"PNG", "JPEG", "WebP", "GIF"},
		Out:      []string{"PNG", "JPEG", "WebP", "GIF"},
		Group:    GroupImages,
		Icon:     "compress",
		Status:   Live,
		Keywords: []string{"optimise", "optimize", "smaller", "lossless", "tinypng", "shrink"},
	},
	{
		Name:     "image-vectorize",
		Title:    "Vectorize an image",
		Summary:  "Traces a colour photo, illustration or logo into clean SVG vector paths with vtracer.",
		In:       []string{"PNG", "JPEG", "WebP", "GIF", "BMP", "TIFF"},
		Out:      []string{"SVG"},
		Group:    GroupImages,
		Icon:     "svg",
		Status:   Live,
		Keywords: []string{"vectorize", "vectorise", "trace", "vtracer", "svg", "photo to svg", "logo to svg"},
	},
}
