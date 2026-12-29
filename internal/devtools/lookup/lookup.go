// Package lookup asks the two public Brazilian registries the developer tools
// use: ViaCEP for an address and BrasilAPI for a company. The web app's proxy
// and the desktop app share it.
package lookup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/devtools"
)

const (
	viaCEPBase   = "https://viacep.com.br/ws"
	brasilAPIURL = "https://brasilapi.com.br/api/cnpj/v1"

	// timeout bounds one outbound call; the screen shows a retry, so a slow
	// upstream should fail fast rather than hold a worker.
	timeout = 8 * time.Second
	// maxBody is far above a CEP or CNPJ record and far below anything that
	// would hurt a small container.
	maxBody = 1 << 20
)

var (
	cepPattern  = regexp.MustCompile(`^\d{8}$`)
	cnpjPattern = regexp.MustCompile(`^[0-9A-Z]{12}\d{2}$`)
)

var (
	// ErrInvalid is a value refused before any request.
	ErrInvalid = errors.New("lookup: not a value this registry holds")
	// ErrNotFound is a value the registry does not have.
	ErrNotFound = errors.New("lookup: no record")
	// ErrUnreachable is a provider that did not answer.
	ErrUnreachable = errors.New("lookup: the provider did not answer")
	// ErrFailed is an answer that is not a record.
	ErrFailed = errors.New("lookup: the provider failed")
)

// Client looks records up. The hosts are fixed and the value is checked before
// it is placed in a URL, which leaves no way to point a request elsewhere.
type Client struct {
	http     *http.Client
	cepBase  string
	cnpjBase string
}

// New returns a client using h. A nil h gets one with a timeout and redirects
// refused so an upstream 3xx cannot redirect to an unexpected host.
func New(h *http.Client) *Client {
	if h == nil {
		h = &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	return &Client{http: h, cepBase: viaCEPBase, cnpjBase: brasilAPIURL}
}

// CEP returns ViaCEP's record of eight digits.
func (c *Client) CEP(ctx context.Context, cep string) (json.RawMessage, error) {
	if !cepPattern.MatchString(cep) {
		return nil, ErrInvalid
	}

	body, err := c.get(ctx, c.cepBase+"/"+cep+"/json/")
	if err != nil {
		return nil, err
	}

	// ViaCEP answers 200 with {"erro": true} (or "true") for a missing CEP.
	var probe struct {
		Erro any `json:"erro"`
	}
	if json.Unmarshal(body, &probe) == nil && (probe.Erro == true || probe.Erro == "true") {
		return nil, ErrNotFound
	}

	return body, nil
}

// CNPJ returns BrasilAPI's record of fourteen characters.
func (c *Client) CNPJ(ctx context.Context, cnpj string) (json.RawMessage, error) {
	if !cnpjPattern.MatchString(cnpj) {
		return nil, ErrInvalid
	}

	return c.get(ctx, c.cnpjBase+"/"+cnpj)
}

// get returns the JSON body of a 200. A provider's own error text is never
// passed on.
func (c *Client) get(ctx context.Context, url string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("lookup: build request: %w", err)
	}

	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("%w: read the body: %w", ErrUnreachable, err)
	}

	trimmed := bytes.TrimSpace(body)

	switch {
	case resp.StatusCode == http.StatusOK && len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed):
		return body, nil
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest:
		return nil, ErrNotFound
	}

	return nil, ErrFailed
}

// Field is one line of a record: Key names it for a screen to label.
type Field struct {
	Key   string
	Value string
}

func record(body []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()

	var out map[string]any
	if err := dec.Decode(&out); err != nil || out == nil {
		if err == nil {
			return nil, ErrFailed
		}

		return nil, fmt.Errorf("%w: %w", ErrFailed, err)
	}

	return out, nil
}

// text is a record's value as the screen shows it, empty when it has none.
func text(r map[string]any, key string) string {
	switch v := r[key].(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case bool:
		return strconv.FormatBool(v)
	}

	return ""
}

func present(fields []Field) []Field {
	out := fields[:0]

	for _, f := range fields {
		if f.Value != "" {
			out = append(out, f)
		}
	}

	return out
}

func joined(separator string, values ...string) string {
	var out []string

	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}

	return strings.Join(out, separator)
}

// CEPFields are the lines of an address record, empty ones left out.
func CEPFields(body []byte) ([]Field, error) {
	r, err := record(body)
	if err != nil {
		return nil, err
	}

	return present([]Field{
		{"cep", text(r, "cep")},
		{"street", text(r, "logradouro")},
		{"complement", text(r, "complemento")},
		{"district", text(r, "bairro")},
		{"city", text(r, "localidade")},
		{"state", text(r, "uf")},
		{"ibge", text(r, "ibge")},
		{"ddd", text(r, "ddd")},
	}), nil
}

// CNPJFields are the lines of a company record, empty ones left out.
func CNPJFields(body []byte) ([]Field, error) {
	r, err := record(body)
	if err != nil {
		return nil, err
	}

	cnpj := text(r, "cnpj")
	if cnpj != "" {
		cnpj = devtools.CNPJFormat(cnpj)
	}

	city := joined("/", text(r, "municipio"), text(r, "uf"))

	return present([]Field{
		{"cnpj", cnpj},
		{"legal_name", text(r, "razao_social")},
		{"trade_name", text(r, "nome_fantasia")},
		{"status", text(r, "descricao_situacao_cadastral")},
		{"opened", text(r, "data_inicio_atividade")},
		{"activity", text(r, "cnae_fiscal_descricao")},
		{"nature", text(r, "natureza_juridica")},
		{"size", text(r, "porte")},
		{"address", joined(", ", text(r, "logradouro"), text(r, "numero"), text(r, "bairro"))},
		{"city", city},
		{"cep", text(r, "cep")},
		{"phone", text(r, "ddd_telefone_1")},
	}), nil
}
