package desktopui

import (
	"encoding/base64"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
	brlookup "github.com/AlexGalhardo/toolsusy/internal/devtools/lookup"
)

func (f toolFixture) see(t *testing.T, texts ...string) {
	t.Helper()

	for _, text := range texts {
		waitFor(t, f.tt, "the screen to show "+text+": "+strings.Join(f.tt.Texts(), " | "),
			func() bool { return f.tt.HasText(text) })
	}
}

func (f toolFixture) click(t *testing.T, label string) {
	t.Helper()

	if err := f.tt.Click(label); err != nil {
		t.Fatal(err)
	}

	f.tt.Frame()
}

func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestJSONSchemaAndDiffScreens(t *testing.T) {
	f := newToolFixture(t, nil)

	f.app.OpenTool("json-schema")
	f.see(t, "The document is not valid. Problems: 2", "$.name  shorter than 2 characters")

	f.app.dev.schema.document.Set(`{"name":"Al","age":3}`)
	f.see(t, "The document is valid.")

	f.app.dev.schema.document.Set(`{"name":`)
	f.see(t, "Document: Line 1, column 9: Unexpected end of JSON input")

	f.app.dev.schema.mode.Set(1)
	f.see(t, "Detected format: anthropic. Nothing to fix.")

	f.app.OpenTool("diff")
	f.see(t, "Lines added: 2, removed: 1", "- two", "+ four")

	f.click(t, "Copy Differences")

	if got := f.tt.Clipboard(); got != "  one\n- two\n+ 2\n  three\n+ four" {
		t.Errorf("clipboard = %q", got)
	}

	f.app.dev.diff.mode.Set(1)
	f.see(t, "Left: Line 1, column 1: Unexpected token 'o'")

	f.app.dev.diff.left.Set(`{"a":1,"b":2}`)
	f.app.dev.diff.right.Set(`{"b":2,"a":1}`)
	f.see(t, "The documents are equal. Key order does not count.")

	checkHygiene(t, f.tt)
}

func TestHashScreenHashesTextAndFiles(t *testing.T) {
	f := newToolFixture(t, nil)

	f.app.OpenTool("hash")
	f.see(t, "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824")
	f.click(t, "Copy MD5")

	if got := f.tt.Clipboard(); got != "5d41402abc4b2a76b9719d911017c592" {
		t.Errorf("clipboard = %q", got)
	}

	path := writeFile(t, "abc.bin", []byte("abc"))
	f.app.hashFile(path)
	f.see(t, "abc.bin", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad")

	f.app.hashFile(filepath.Dir(path))
	f.see(t, "That path is not a regular file.")

	checkHygiene(t, f.tt)
}

func TestSecretScreens(t *testing.T) {
	f := newToolFixture(t, nil)

	f.app.OpenTool("password")
	f.see(t, "bits of entropy · very strong")

	first := f.app.dev.pass.password.Peek()
	if len(first) != 20 {
		t.Fatalf("password = %q", first)
	}

	f.click(t, "Generate another")

	if f.app.dev.pass.password.Peek() == first {
		t.Error("the password did not change")
	}

	for _, on := range []string{"Lowercase (a-z)", "Uppercase (A-Z)", "Digits (0-9)", "Symbols"} {
		f.click(t, on)
	}

	f.see(t, "choose at least one character type")

	f.app.OpenTool("uuid")
	f.see(t, "Identifiers")

	if ids := strings.Split(f.app.dev.uuid.ids.Peek(), "\n"); len(ids) != 5 || ids[0][14] != '7' {
		t.Fatalf("ids = %q", ids)
	}

	f.app.dev.uuid.probe.Set("018bcfe5-6800-7000-8000-000000000000")
	f.see(t, "UUID v7 made at 2023-11-14T22:13:20.000Z")

	encode := base64.RawURLEncoding.EncodeToString
	token := encode([]byte(`{"alg":"HS256"}`)) + "." + encode([]byte(`{"sub":"ada","exp":1700000000}`)) + ".sig"

	f.app.OpenTool("jwt-decode")
	f.see(t, "does not check the signature")
	f.app.dev.jwt.token.Set(token)
	f.see(t, `"sub": "ada"`, "Expired: exp 2023-11-14T22:13:20.000Z")
	f.app.dev.jwt.token.Set("nope")
	f.see(t, "a JWT has three dot-separated parts")

	checkHygiene(t, f.tt)
}

func TestBase64ScreenEncodesDecodesAndReadsFiles(t *testing.T) {
	f := newToolFixture(t, nil)

	f.app.OpenTool("base64")
	f.see(t, "SGVsbG8sIHRvb2xzdXN5IQ==")

	f.app.dev.base64.mode.Set(1)
	f.see(t, "That is not valid Base64")
	f.app.dev.base64.text.Set("b2zDoQ==")
	f.see(t, "olá")

	f.app.encodeFile(writeFile(t, "raw.bin", []byte{0xfb, 0xff, 0xfe, 0x00}))
	f.see(t, "raw.bin · 4 B", "+//+AA==")

	// Replacing an attached file without removing the first must update the banner.
	f.app.encodeFile(writeFile(t, "next.bin", []byte("abcdef")))
	f.see(t, "next.bin · 6 B", "YWJjZGVm")
	if f.tt.HasText("raw.bin · 4 B") {
		t.Error("old attached file banner stayed on screen after replacing file")
	}

	f.app.encodeFile(writeFile(t, "big.bin", make([]byte, devtools.MaxInput+1)))
	f.see(t, "The file is over the 2 MB limit of this tool.")

	checkHygiene(t, f.tt)
}

func TestDocumentAndPeopleScreens(t *testing.T) {
	f := newToolFixture(t, nil)

	f.app.OpenTool("cpf-cnpj")
	f.tt.Frame()
	f.click(t, "Generate a pair")

	if cpf, cnpj := f.app.dev.docs.madeCPF.Peek(), f.app.dev.docs.madeCNPJ.Peek(); !devtools.CPFValid(cpf) ||
		!devtools.CNPJValid(cnpj) || !strings.Contains(cpf, "-") {
		t.Errorf("pair = %q, %q", cpf, cnpj)
	}

	f.app.dev.docs.cpf.Set("529.982.247-25")
	f.see(t, "The check digits are correct.")
	f.app.dev.docs.cpf.Set("529.982.247-24")
	f.see(t, "The check digits are wrong.")

	f.app.OpenTool("fake-person")
	f.see(t, "@example.com", `"birthDate"`)
	f.app.dev.people.format.Set(1)
	f.see(t, "name,email,cpf,birthDate")

	checkHygiene(t, f.tt)
}

type toServer struct{ url string }

func (r toServer) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme = "http"
	req.URL.Host = strings.TrimPrefix(r.url, "http://")

	return http.DefaultTransport.RoundTrip(req)
}

func TestLookupScreensAskOnlyWhenToldAndExplainFailures(t *testing.T) {
	f := newToolFixture(t, nil)

	var asked []string

	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release

		asked = append(asked, r.URL.Path)

		switch {
		case strings.Contains(r.URL.Path, "99999999"):
			_, _ = w.Write([]byte(`{"erro":"true"}`))
		case strings.Contains(r.URL.Path, "11222333000181"):
			_, _ = w.Write(
				[]byte(`{"cnpj":"11222333000181","razao_social":"ACME LTDA","municipio":"Recife","uf":"PE"}`),
			)
		default:
			_, _ = w.Write([]byte(`{"cep":"01310-100","logradouro":"Avenida Paulista"}`))
		}
	}))
	t.Cleanup(srv.Close)

	f.app.lookups = brlookup.New(&http.Client{Transport: toServer{url: srv.URL}})

	f.app.OpenTool("cep-lookup")
	f.see(t, "Online")
	f.app.dev.cep.input.Set("0131")
	f.see(t, "A CEP has eight digits.")
	f.app.dev.cep.input.Set("01310-100")
	f.tt.Frame()

	if f.app.dev.cep.state.Peek().value != "" {
		t.Fatal("asked before the person did")
	}

	f.click(t, "Look up")
	f.see(t, "Looking up…")
	close(release)
	f.see(t, "Avenida Paulista", "Street")

	// A record never stays under a different number.
	f.app.dev.cep.input.Set("99999-999")
	f.tt.Frame()

	if f.tt.HasText("Avenida Paulista") {
		t.Error("the old record is still shown")
	}

	f.click(t, "Look up")
	f.see(t, "Nothing is registered under that number.")

	f.app.OpenTool("cnpj-lookup")
	f.app.dev.cnpj.input.Set("11.222.333/0001-82")
	f.see(t, "The check digits are wrong, so nothing was looked up.")
	f.app.dev.cnpj.input.Set("11.222.333/0001-81")
	f.tt.Frame()
	f.click(t, "Look up")
	f.see(t, "ACME LTDA", "Recife/PE", "11.222.333/0001-81")

	if want := []string{"/ws/01310100/json/", "/ws/99999999/json/", "/api/cnpj/v1/11222333000181"}; !slices.Equal(
		asked, want) {
		t.Errorf("requests = %q, want %q", asked, want)
	}

	checkHygiene(t, f.tt)
}

func TestLLMScreens(t *testing.T) {
	f := newToolFixture(t, nil)

	f.app.OpenTool("token-count")
	f.app.dev.tokens.text.Set(strings.Repeat("1234567 ", 1000))
	f.see(t, "3,000", "3,900", "8,000")

	f.app.OpenTool("llm-clean")
	f.see(t, "JSON values found: 1", "Repaired: trailing commas were removed.", `"name": "toolsusy"`)

	f.app.OpenTool("llm-cost")
	f.see(t, "Claude Fable 5.1", "$0.045", "$45.00")
	f.app.dev.price.prices[0].input.Set(0)
	f.see(t, "$0.025")
	f.click(t, "Reset prices")
	f.see(t, "$0.045")

	f.app.OpenTool("chat-template")
	f.see(t, `"system": "You answer in one sentence."`)
	f.app.dev.chat.direction.Set(1)
	f.see(t, `"role": "system"`)
	f.app.dev.chat.text[1].Set("[]")
	f.see(t, "expected an object with a messages array")

	checkHygiene(t, f.tt)
}

// The newest input wins, however long an earlier one takes.
func TestAResultAlwaysMatchesTheLastInput(t *testing.T) {
	f := newToolFixture(t, nil)
	f.app.OpenTool("token-count")
	f.tt.Frame()

	f.app.dev.tokens.text.Set(strings.Repeat("word ", 300_000))
	f.tt.Frame()
	f.app.dev.tokens.text.Set("one two")
	f.tt.Frame()

	waitFor(t, f.tt, "the last count", func() bool { return !f.app.dev.tokens.task.busy.Peek() })

	if got := f.app.dev.tokens.task.result.Peek().stats.Words; got != 2 {
		t.Errorf("words = %d, want 2", got)
	}
}

// Tokens, passwords and lookups belong to the account that typed them.
func TestSigningOutForgetsTheDeveloperScreens(t *testing.T) {
	f := newToolFixture(t, nil)

	f.app.OpenTool("jwt-decode")
	f.app.dev.jwt.token.Set("secret.token.value")
	f.app.dev.cep.input.Set("01310100")
	f.app.dev.hash.key.Set("hmac-key")
	f.app.HandleHomeDrop([]string{writeFile(t, "private.json", []byte(`{"a":1}`))})
	waitFor(t, f.tt, "the drop", func() bool { return len(f.app.dev.drop.Peek().paths) == 1 })

	before := f.app.dev
	f.app.SignOut()
	f.tt.Frame()

	if before.ctx.Err() == nil {
		t.Error("the old screens' work was not cancelled")
	}

	d := f.app.dev
	if d.jwt.token.Peek() != "" || d.cep.input.Peek() != "" || d.hash.key.Peek() != "" ||
		len(d.drop.Peek().paths) != 0 {
		t.Error("what one account typed survived its sign-out")
	}
}

func TestDroppingOnHomeSuggestsTheToolsThatReadTheFiles(t *testing.T) {
	f := newToolFixture(t, nil)

	suggested := func(paths ...string) []string {
		f.app.OpenHome("", "home")
		f.tt.Frame()
		f.app.HandleHomeDrop(paths)
		waitFor(t, f.tt, "the suggestions", func() bool { return len(f.app.dev.drop.Peek().paths) == len(paths) })

		var names []string
		for _, e := range f.app.suggestions(f.app.dev.drop.Peek()) {
			names = append(names, e.Name)
		}

		return names
	}

	has := func(t *testing.T, got []string, want []string, without ...string) {
		t.Helper()

		for _, name := range want {
			if !slices.Contains(got, name) {
				t.Errorf("suggestions %q lack %s", got, name)
			}
		}

		for _, name := range without {
			if slices.Contains(got, name) {
				t.Errorf("suggestions %q offer %s", got, name)
			}
		}
	}

	png := writeSeedPNG(t, t.TempDir(), "photo.png", 8, 8)
	got := suggested(png)
	has(t, got, []string{"image-convert", "pixels-to-svg", "hash", "base64"}, "pdf-merge", "token-count")

	if len(got) == 0 || got[0] != "image-convert" {
		t.Errorf("first suggestion of an image = %q", got)
	}

	pdf := writeFile(t, "doc.pdf", []byte(minimalPDF))
	has(t, suggested(pdf), []string{"pdf-merge", "pdf-split", "hash"}, "image-convert", "diff")
	has(t, suggested(pdf, pdf), []string{"pdf-merge", "pdf-compare"}, "pdf-split", "hash")

	jsonPath := writeFile(t, "data.json", []byte(`{"a":1}`))
	has(t, suggested(jsonPath), []string{"json-format", "data-convert", "json-schema", "diff", "token-count"},
		"image-convert", "chat-template", "jwt-decode")

	has(t, suggested(writeFile(t, "rows.csv", []byte("a,b\n1,2"))), []string{"data-convert", "diff"}, "json-format")
	has(t, suggested(writeFile(t, "chat.json", []byte(`[{"role":"user","content":"hi"}]`))), []string{"chat-template"})
	has(t, suggested(writeFile(t, "blob.bin", []byte{0, 1, 2, 3})), []string{"hash", "base64"}, "diff", "data-convert")

	// Choosing one opens it with the file in place.
	suggested(jsonPath)
	f.see(t, "Tools that read them:")
	f.click(t, "Format and validate JSON")
	waitFor(t, f.tt, "the file in the data tool", func() bool { return f.app.DataInput.Peek() == `{"a":1}` })

	suggested(writeFile(t, "rows.csv", []byte("a,b\n1,2")))
	f.app.openDropped("data-convert")
	waitFor(t, f.tt, "the CSV in the data tool", func() bool {
		return f.app.DataInput.Peek() == "a,b\n1,2" && f.app.DataFrom.Peek() == string(DataCSV)
	})

	suggested(png)
	f.app.openDropped("pixels-to-svg")
	f.see(t, "photo.png")

	f.app.OpenHome("", "home")
	f.see(t, "Drop any file here", "Toolsusy suggests the tools that read it")

	checkHygiene(t, f.tt)
}

// Every finding and label the screens build from a name has its text.
func TestEveryDeveloperMessageIsTranslated(t *testing.T) {
	for key := range maps.Keys(devtools.English) {
		if got := messagesEN["devmsg."+key]; got != devtools.English[key] {
			t.Errorf("devmsg.%s = %q, want the text of devtools: %q", key, got, devtools.English[key])
		}
	}

	var keys []string

	for name := range devScreens {
		keys = append(keys, "dev.subtitle."+name)
	}

	for _, bits := range []int{0, 50, 70, 100} {
		keys = append(keys, "password.strength."+devtools.Strength(bits))
	}

	cep, err := brlookup.CEPFields([]byte(
		`{"cep":"1","logradouro":"1","complemento":"1","bairro":"1","localidade":"1","uf":"1","ibge":"1","ddd":"1"}`))
	if err != nil {
		t.Fatal(err)
	}

	cnpj, err := brlookup.CNPJFields([]byte(`{"cnpj":"11222333000181","razao_social":"1","nome_fantasia":"1",` +
		`"descricao_situacao_cadastral":"1","data_inicio_atividade":"1","cnae_fiscal_descricao":"1",` +
		`"natureza_juridica":"1","porte":"1","logradouro":"1","municipio":"1","cep":"1","ddd_telefone_1":"1"}`))
	if err != nil {
		t.Fatal(err)
	}

	for _, field := range append(cep, cnpj...) {
		keys = append(keys, "lookup.field."+field.Key)
	}

	for _, key := range keys {
		if messagesEN[key] == "" {
			t.Errorf("%s has no text", key)
		}
	}
}

// A load that fails says so where the person is looking.
func TestAFileThatCannotBeLoadedIsNeverSilent(t *testing.T) {
	f := newToolFixture(t, nil)
	path := writeFile(t, "data.json", []byte(`{"a":1}`))

	f.app.HandleHomeDrop([]string{path})
	waitFor(t, f.tt, "the drop", func() bool { return len(f.app.dev.drop.Peek().paths) == 1 })

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	f.app.openDropped("data-convert")
	f.see(t, "The file could not be opened.")

	// A second field loading does not erase the first one's failure.
	f.app.OpenTool("diff")
	f.tt.Frame()
	f.app.loadDevText("Left", path, f.app.dev.diff.left)
	f.app.loadDevText("Right", writeFile(t, "right.txt", []byte("right")), f.app.dev.diff.right)
	waitFor(t, f.tt, "both loads", func() bool { return f.app.dev.diff.right.Peek() == "right" })
	f.see(t, "The file could not be opened.")

	// A message of one screen does not follow to the next.
	f.app.OpenTool("base64")
	f.tt.Frame()

	if f.app.dev.notice.Peek().text != "" {
		t.Errorf("notice = %+v", f.app.dev.notice.Peek())
	}

	f.app.pickDevFileFailed(errors.New("no dialog"))
	f.app.ActiveRoute.Set(RouteHome)
	f.see(t, "Could not open file picker: no dialog")

	checkHygiene(t, f.tt)
}

func TestQRCodeAndMarkdownNotesScreens(t *testing.T) {
	f := newToolFixture(t, nil)

	// QR Code screen: live scannable bitmap + multi-format exports + embed/share.
	f.app.OpenTool("qr-generate")
	f.see(t, "Scannable QR preview", "PNG (.png)", "WebP (.webp)", "JPEG (.jpeg)", "JPG (.jpg)", "PDF (.pdf)")
	if f.app.dev.qr.bitmap.Peek() == nil {
		t.Fatal("expected initial scannable QR bitmap to be rendered")
	}
	f.click(t, "Copy Embed HTML")
	if got := f.tt.Clipboard(); !strings.Contains(got, "<img src=\"data:image/png;base64,") {
		t.Errorf("embed HTML clipboard = %q", got)
	}
	f.click(t, "Copy Share Link")
	if got := f.tt.Clipboard(); got != "https://alexgalhardo.github.io/toolsusy/" {
		t.Errorf("share link clipboard = %q", got)
	}
	f.app.dev.qr.payload.Set("hello world")
	f.app.dev.qr.eccIdx.Set(3)
	f.tt.Frame()
	f.see(t, "ECC H")
	f.click(t, "Copy Share Link")
	if got := f.tt.Clipboard(); !strings.Contains(got, "payload=hello+world") || !strings.Contains(got, "level=H") {
		t.Errorf("custom text share link = %q", got)
	}

	// Markdown Notes screen: live rendered preview (not raw HTML tags) + Split/Editor/Preview modes.
	f.app.OpenTool("markdown-notes")
	f.see(t, "Live preview", "Architecture Notes", "Checklist")
	for _, txt := range f.tt.Texts() {
		if strings.Contains(txt, "<h1>") || strings.Contains(txt, "<p>") {
			t.Fatalf("markdown preview leaked raw HTML tags: %q", txt)
		}
	}
	f.app.dev.notes.mode.Set(2) // Preview only
	f.tt.Frame()
	f.see(t, "Live preview", "Pure-Go QR encoder with multi-format export")
	f.app.dev.notes.mode.Set(0) // Back to Split
	f.tt.Frame()

	checkHygiene(t, f.tt)
}

func TestTodoListGoogleTasksWorkflow(t *testing.T) {
	f := newToolFixture(t, nil)

	f.app.OpenTool("todo-list")
	f.see(t, "My Tasks", "All tasks", "Starred", "Completed (1)")

	// Create a new list and verify it becomes active.
	f.app.dev.todo.newListInput.Set("Sprint Q1")
	f.click(t, "Create list")
	f.see(t, "Sprint Q1", "No tasks yet. Add your first task above.")

	// Add a starred task with details & due date.
	f.app.dev.todo.taskInput.Set("Audit macOS release")
	f.app.dev.todo.detailsInput.Set("Verify notarized DMG and RPA")
	f.app.dev.todo.dueInput.Set("2027-01-10")
	f.app.dev.todo.newStarred.Set(true)
	f.click(t, "Add task")
	f.see(t, "Audit macOS release", "Verify notarized DMG and RPA", "2027-01-10")

	// Switch to Starred view and confirm the starred task appears.
	f.click(t, "Starred")
	f.see(t, "Audit macOS release", "Sprint Q1")

	// Complete the task -> moves into Completed (1) drawer.
	f.click(t, "Toggle Audit macOS release")
	f.see(t, "Completed (1)")

	// Toggle Markdown checklist panel.
	f.click(t, "Markdown")
	f.see(t, "Markdown checklist")

	checkHygiene(t, f.tt)
}
