package lookup

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

type rewrite struct{ to string }

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme = "http"
	req.URL.Host = strings.TrimPrefix(r.to, "http://")

	return http.DefaultTransport.RoundTrip(req)
}

func upstream(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()

	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	return New(&http.Client{Transport: rewrite{to: srv.URL}})
}

func TestARecordIsReturnedAndAnUnknownOneIsNotFound(t *testing.T) {
	t.Parallel()

	c := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "99999999"):
			_, _ = w.Write([]byte(`{"erro":"true"}`))
		case strings.Contains(r.URL.Path, "11222333000181"):
			_, _ = w.Write([]byte(`{"cnpj":"11222333000181","razao_social":"ACME","porte":null,"numero":"10"}`))
		default:
			_, _ = w.Write([]byte(`{"cep":"01310-100","logradouro":"Avenida Paulista","complemento":"","ddd":"11"}`))
		}
	})

	ctx := context.Background()

	body, err := c.CEP(ctx, "01310100")
	if err != nil {
		t.Fatal(err)
	}

	fields, err := CEPFields(body)
	want := []Field{{"cep", "01310-100"}, {"street", "Avenida Paulista"}, {"ddd", "11"}}

	if err != nil || !slices.Equal(fields, want) {
		t.Errorf("fields = %v, %v", fields, err)
	}

	if _, err := c.CEP(ctx, "99999999"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown CEP: %v", err)
	}

	body, err = c.CNPJ(ctx, "11222333000181")
	if err != nil {
		t.Fatal(err)
	}

	fields, err = CNPJFields(body)
	want = []Field{{"cnpj", "11.222.333/0001-81"}, {"legal_name", "ACME"}, {"address", "10"}}

	if err != nil || !slices.Equal(fields, want) {
		t.Errorf("fields = %v, %v", fields, err)
	}
}

// The value goes into a URL, so anything but the expected shape is refused
// before a request is made.
func TestAnythingElseMakesNoRequest(t *testing.T) {
	t.Parallel()

	called := false
	c := upstream(t, func(http.ResponseWriter, *http.Request) { called = true })

	for _, bad := range []string{"1234567", "0131010a", "../../x", "01310100/../../etc", ""} {
		if _, err := c.CEP(context.Background(), bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("CEP %q: %v", bad, err)
		}

		if _, err := c.CNPJ(context.Background(), bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("CNPJ %q: %v", bad, err)
		}
	}

	if called {
		t.Fatal("a refused value still reached the provider")
	}
}

func TestProviderFailuresNeverCarryTheirBody(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]error{
		http.StatusInternalServerError: ErrFailed,
		http.StatusNotFound:            ErrNotFound,
		http.StatusBadRequest:          ErrNotFound,
		http.StatusTooManyRequests:     ErrFailed,
	} {
		c := upstream(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte("stack trace with secret-token"))
		})

		body, err := c.CNPJ(context.Background(), "11222333000181")
		if !errors.Is(err, want) || body != nil || strings.Contains(err.Error(), "secret-token") {
			t.Errorf("status %d: body = %s, err = %v", status, body, err)
		}
	}

	c := upstream(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) })
	if _, err := c.CEP(context.Background(), "01310100"); !errors.Is(err, ErrFailed) {
		t.Errorf("not JSON: %v", err)
	}

	gone := New(&http.Client{Transport: rewrite{to: "http://127.0.0.1:1"}})
	if _, err := gone.CEP(context.Background(), "01310100"); !errors.Is(err, ErrUnreachable) {
		t.Errorf("unreachable: %v", err)
	}
}
