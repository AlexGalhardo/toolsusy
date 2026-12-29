package errorreport_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/AlexGalhardo/toolsusy/internal/errorreport"
)

func TestFormatMarkdownAndBuildIssueURL(t *testing.T) {
	t.Parallel()

	rep := errorreport.Report{
		ID:          "rep-1",
		Fingerprint: "0123456789abcdef",
		Area:        "engine",
		Target:      "pdf-to-png",
		Title:       "[engine] pdf-to-png: render failed",
		Message:     `render failed for C:\Users\Alice\secret.pdf with key vk_live_12345`,
		AppVersion:  "0.13.0",
		OS:          "windows",
		Arch:        "amd64",
		Context: map[string]string{
			"dpi":      "300",
			"password": "should-never-appear",
		},
		WhereToLook: []string{"internal/pdf/render.go:42"},
		LogTail:     []string{"starting render", "Authorization: Bearer secret123"},
		OccurredAt:  time.Date(2026, 12, 29, 18, 0, 0, 0, time.UTC),
	}

	md := errorreport.FormatMarkdown(rep)
	for _, want := range []string{
		"**Area**: `engine`",
		"**Target**: `pdf-to-png`",
		"**App version**: `0.13.0`",
		"**OS/Arch**: `windows/amd64`",
		"## Context",
		"## Where to look",
		"`internal/pdf/render.go:42`",
		"## Sanitized log tail",
		"<!-- toolsusy-fp:0123456789abcdef -->",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("FormatMarkdown missing %q:\n%s", want, md)
		}
	}
	for _, forbidden := range []string{"Alice", "vk_live_12345", "should-never-appear", "secret123"} {
		if strings.Contains(md, forbidden) {
			t.Errorf("FormatMarkdown leaked %q:\n%s", forbidden, md)
		}
	}

	issueURL := errorreport.BuildIssueURL("", rep)
	if len(issueURL) > errorreport.MaxIssueURLLength {
		t.Fatalf("issueURL length %d exceeds MaxIssueURLLength %d", len(issueURL), errorreport.MaxIssueURLLength)
	}
	parsed, err := url.Parse(issueURL)
	if err != nil {
		t.Fatalf("url.Parse(issueURL): %v", err)
	}
	if parsed.Host != "github.com" || parsed.Path != "/AlexGalhardo/toolsusy/issues/new" {
		t.Fatalf("unexpected URL host/path: %s%s", parsed.Host, parsed.Path)
	}
	q := parsed.Query()
	if q.Get("labels") != errorreport.DefaultIssueLabel {
		t.Fatalf("labels = %q, want %q", q.Get("labels"), errorreport.DefaultIssueLabel)
	}
	if !strings.Contains(q.Get("body"), "<!-- toolsusy-fp:0123456789abcdef -->") {
		t.Fatalf("URL body missing fingerprint marker: %s", q.Get("body"))
	}

	// Verify very large reports are bounded while preserving the marker.
	huge := rep
	huge.Stack = strings.Repeat("goroutine frame internal/jobs/worker.go:42\n", 400)
	huge.LogTail = make([]string, 50)
	for i := range huge.LogTail {
		huge.LogTail[i] = strings.Repeat("log-entry-data-", 15)
	}
	boundedURL := errorreport.BuildIssueURL("", huge)
	if len(boundedURL) > errorreport.MaxIssueURLLength {
		t.Fatalf("boundedURL length %d exceeds MaxIssueURLLength %d", len(boundedURL), errorreport.MaxIssueURLLength)
	}
	boundedParsed, err := url.Parse(boundedURL)
	if err != nil {
		t.Fatalf("url.Parse(boundedURL): %v", err)
	}
	if !strings.Contains(boundedParsed.Query().Get("body"), "<!-- toolsusy-fp:0123456789abcdef -->") {
		t.Fatal("bounded URL dropped fingerprint marker")
	}
}

func TestGitHubClientTestToken(t *testing.T) {
	t.Parallel()

	var hitIssues bool
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/issues") {
			hitIssues = true
		}
		gotAuth = r.Header.Get("Authorization")
		if r.Method == http.MethodGet && r.URL.Path == "/repos/AlexGalhardo/toolsusy" {
			if gotAuth == "Bearer good-token" {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"full_name":"AlexGalhardo/toolsusy"}`))
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	goodClient, err := errorreport.NewGitHubClient(errorreport.GitHubConfig{
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
		Token:      "good-token",
	})
	if err != nil {
		t.Fatalf("NewGitHubClient: %v", err)
	}
	if err := goodClient.TestToken(context.Background()); err != nil {
		t.Fatalf("TestToken(good): %v", err)
	}
	if hitIssues {
		t.Fatal("TestToken must never touch /issues endpoint")
	}

	badClient, err := errorreport.NewGitHubClient(errorreport.GitHubConfig{
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
		Token:      "bad-token",
	})
	if err != nil {
		t.Fatalf("NewGitHubClient(bad): %v", err)
	}
	if err := badClient.TestToken(context.Background()); err == nil {
		t.Fatal("TestToken(bad) = nil, want 401 error")
	}
}

func TestGitHubClientSubmitReportCreatesNewIssue(t *testing.T) {
	t.Parallel()

	var searchQuery string
	var createdPayload struct {
		Title  string   `json:"title"`
		Body   string   `json:"body"`
		Labels []string `json:"labels"`
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/search/issues":
			searchQuery = r.URL.Query().Get("q")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/AlexGalhardo/toolsusy/issues":
			if err := json.NewDecoder(r.Body).Decode(&createdPayload); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"number":101,"html_url":"https://github.com/AlexGalhardo/toolsusy/issues/101"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client, err := errorreport.NewGitHubClient(errorreport.GitHubConfig{
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
		Token:      "test-pat",
	})
	if err != nil {
		t.Fatalf("NewGitHubClient: %v", err)
	}

	rep := errorreport.Report{
		Fingerprint: "deadbeef01234567",
		Area:        "pipeline",
		Target:      "video-compress",
		Message:     "ffmpeg crashed with exit code 139",
		AppVersion:  "0.13.0",
		OS:          "linux",
		Arch:        "amd64",
	}

	res, err := client.SubmitReport(context.Background(), rep)
	if err != nil {
		t.Fatalf("SubmitReport: %v", err)
	}
	if !res.Created || res.Commented || res.IssueNumber != 101 {
		t.Fatalf("unexpected SubmitResult: %+v", res)
	}
	if !strings.Contains(searchQuery, "toolsusy-fp:deadbeef01234567") ||
		!strings.Contains(searchQuery, "label:auto-report") {
		t.Fatalf("unexpected search query: %q", searchQuery)
	}
	if len(createdPayload.Labels) != 1 || createdPayload.Labels[0] != "auto-report" {
		t.Fatalf("unexpected labels: %v", createdPayload.Labels)
	}
	if !strings.Contains(createdPayload.Body, "<!-- toolsusy-fp:deadbeef01234567 -->") {
		t.Fatalf("created issue body missing fingerprint marker:\n%s", createdPayload.Body)
	}
}

func TestGitHubClientSubmitReportCommentsOnExistingOpenIssue(t *testing.T) {
	t.Parallel()

	var commentBody string
	var createdNewIssue bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/search/issues":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(
				[]byte(
					`{"items":[{"number":77,"html_url":"https://github.com/AlexGalhardo/toolsusy/issues/77","body":"existing\n<!-- toolsusy-fp:aabbccdd11223344 -->"}]}`,
				),
			)
		case r.Method == http.MethodPost && r.URL.Path == "/repos/AlexGalhardo/toolsusy/issues/77/comments":
			var body struct {
				Body string `json:"body"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			commentBody = body.Body
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":999}`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/AlexGalhardo/toolsusy/issues":
			createdNewIssue = true
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client, err := errorreport.NewGitHubClient(errorreport.GitHubConfig{
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
		Token:      "test-pat",
	})
	if err != nil {
		t.Fatalf("NewGitHubClient: %v", err)
	}

	rep := errorreport.Report{
		Fingerprint: "aabbccdd11223344",
		Area:        "http",
		Target:      "POST /api/v1/convert",
		Message:     "unexpected internal error",
		AppVersion:  "0.13.0",
		OS:          "darwin",
		Arch:        "arm64",
	}

	res, err := client.SubmitReport(context.Background(), rep)
	if err != nil {
		t.Fatalf("SubmitReport: %v", err)
	}
	if createdNewIssue {
		t.Fatal("should not create a new issue when an open issue with the same fingerprint exists")
	}
	if !res.Commented || res.Created || res.IssueNumber != 77 {
		t.Fatalf("unexpected SubmitResult: %+v", res)
	}
	if !strings.Contains(commentBody, "<!-- toolsusy-fp:aabbccdd11223344 -->") {
		t.Fatalf("comment body missing fingerprint marker:\n%s", commentBody)
	}
}
