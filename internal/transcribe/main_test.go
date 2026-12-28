package transcribe_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestMain also makes this test binary a fake whisper-cli: the runner gives an
// engine a minimal environment, so the fake is picked by the arguments and its
// behaviour by the content of the model file.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == "-m" {
		os.Exit(fakeWhisper(os.Args[1:]))
	}

	os.Exit(m.Run())
}

// whisperJSON is the shape output_json writes in examples/cli/cli.cpp of
// whisper.cpp v1.9.6; text goes in unescaped but for quotes and backslashes.
func whisperJSON(language, segments string) string {
	return "{\n\t\"systeminfo\": \"AVX = 1\",\n\t\"model\": {\n\t\t\"type\": \"tiny\",\n\t\t\"multilingual\": true\n\t},\n" +
		"\t\"params\": {\n\t\t\"model\": \"C:\\\\models\\\\ggml-tiny.bin\",\n\t\t\"language\": \"auto\",\n\t\t\"translate\": false\n\t},\n" +
		"\t\"result\": {\n\t\t\"language\": \"" + language + "\"\n\t},\n\t\"transcription\": [\n" + segments + "\t]\n}\n"
}

func whisperSegment(from, to int, text string, last bool) string {
	end := "},\n"
	if last {
		end = "}\n"
	}

	return fmt.Sprintf(
		"\t\t{\n\t\t\t\"timestamps\": {\n\t\t\t\t\"from\": \"00:00:00,000\",\n\t\t\t\t\"to\": \"00:00:00,000\"\n"+
			"\t\t\t},\n\t\t\t\"offsets\": {\n\t\t\t\t\"from\": %d,\n\t\t\t\t\"to\": %d\n\t\t\t},\n\t\t\t\"text\": \"%s\"\n\t\t%s",
		from,
		to,
		text,
		end,
	)
}

func fakeWhisper(args []string) int {
	value := func(flag string) string {
		if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}

		return ""
	}

	model := value("-m")

	scenario, err := os.ReadFile(model)
	if err != nil {
		return 3
	}

	if err := os.WriteFile(model+".args", []byte(strings.Join(args, "\n")), 0o600); err != nil {
		return 3
	}

	var out string

	switch string(scenario) {
	case "ok":
		out = whisperJSON("pt", whisperSegment(0, 1500, " Olá, \\\"mundo\\\".", false)+
			whisperSegment(1500, 30000, " Tchau.", true))
	case "control":
		out = whisperJSON("en", whisperSegment(0, 500, " a\tb\nc \\\\ d\x01\xff", true))
	case "silence":
		out = whisperJSON("en", "")
	case "name":
		out = whisperJSON("de", whisperSegment(100, 200, filepath.Base(value("-f")), true))
	case "truncated":
		out = whisperJSON("en", "")[:120]
	case "nothing":
		fmt.Fprintln(os.Stderr, "error: unknown argument: -oj\n\nusage: whisper-cli [options]")

		return 0
	case "fail":
		fmt.Fprintln(os.Stderr, "error: failed to initialize whisper context")

		return 3
	case "sleep":
		time.Sleep(time.Minute)

		return 0
	default:
		return 2
	}

	if err := os.WriteFile(value("-of")+".json", []byte(out), 0o600); err != nil {
		return 1
	}

	return 0
}
