import { type ToolForm } from "../toolForm";

/**
 * The transcription tool's form.
 *
 * The media types are the server's own, and a Go test asserts the two lists
 * agree. The models are asked of the server, because which ones are installed
 * is something only it knows.
 */
const media = [
  "audio/mpeg",
  "audio/wav",
  "audio/flac",
  "audio/ogg",
  "audio/aac",
  "audio/x-m4a",
  "audio/aiff",
  "audio/amr",
  "audio/x-ms-wma",
  "video/mp4",
  "video/webm",
  "video/x-matroska",
  "video/quicktime",
  "video/x-msvideo",
];

export const transcribeForms: Record<string, ToolForm> = {
  transcribe: {
    files: "one",
    accept: media,
    note: "Speech is recognised on this server: the recording is not sent anywhere else. A long one takes a while, and the progress moves as each five minutes are done.",
    fields: [
      {
        name: "language",
        label: "Language",
        kind: "text",
        placeholder: "detect",
        help: "The language spoken, as a code such as en, pt or es. Leave it empty to detect it.",
      },
      {
        name: "model",
        label: "Model",
        kind: "choice",
        choices: [],
        help: "A larger model is more accurate and slower.",
      },
      {
        name: "formats",
        label: "Output",
        kind: "choice",
        choices: ["srt", "vtt", "txt"],
        help: "SRT and VTT are subtitles, TXT is the text alone. The default writes all three.",
      },
    ],
    loadChoices: async (): Promise<Record<string, string[]>> => {
      const response = await fetch("/api/v1/tools/transcribe/models", {
        headers: { Accept: "application/json" },
        credentials: "same-origin",
      });

      if (!response.ok) {
        return {};
      }

      return { model: ((await response.json()) as { models: string[] }).models };
    },
  },
};
