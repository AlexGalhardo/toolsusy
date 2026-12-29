package catalog

// audioCatalog is the audio conversion and transcription domain (S4.4 and
// S4.5).
//
// A catalogue entry is written when the tool is planned, not when it ships:
// Status says which. See the package comment for why a missing tool is listed
// rather than silently absent.
//
// `audio-convert` is not here for the same reason `image-convert` is not in
// imageCatalog: its entry is already in catalog.go's pixelCatalog slice, and
// repeating it would list it twice.
var audioCatalog = []Tool{
	{
		Name:  "audio-convert",
		Title: "Convert audio",
		Summary: "To MP3, WAV, FLAC, Ogg or AAC from any audio recording, or takes the audio out " +
			"of a video, with the bitrate under your control.",
		In: []string{
			"MP3", "WAV", "FLAC", "OGG", "AAC", "M4A", "AIFF", "AMR", "WMA",
			"MP4", "WebM", "MKV", "MOV", "AVI",
		},
		Out:      []string{"MP3", "WAV", "FLAC", "OGG", "AAC"},
		Group:    GroupVideo,
		Icon:     "audio",
		Status:   Live,
		Keywords: []string{"mp3", "wav", "flac", "bitrate", "extract audio", "video to mp3", "voice memo"},
	},
	{
		Name:  "transcribe",
		Title: "Transcribe audio and video",
		Summary: "Writes down what is said in an audio or video file, as plain text or as SRT and VTT " +
			"subtitles. It runs on this server: the recording is not sent anywhere else.",
		In: []string{
			"MP3", "WAV", "FLAC", "OGG", "AAC", "M4A", "AIFF", "AMR", "WMA",
			"MP4", "WebM", "MKV", "MOV", "AVI",
		},
		Out:      []string{"TXT", "SRT", "VTT"},
		Group:    GroupVideo,
		Icon:     "audio",
		Status:   Live,
		Keywords: []string{"transcription", "subtitles", "captions", "speech to text", "whisper", "voice memo"},
		Unavailable: "Not available on this server: it needs the whisper.cpp engine and an " +
			"installed speech model.",
	},
}
