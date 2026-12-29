package errorreport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultRepo is the upstream GitHub repository for auto-reported issues.
	DefaultRepo = "AlexGalhardo/toolsusy"

	// DefaultIssueLabel is applied to issues created via error reporting.
	DefaultIssueLabel = "auto-report"

	// DefaultGitHubAPIBaseURL is the default GitHub REST API base URL.
	DefaultGitHubAPIBaseURL = "https://api.github.com"

	// MaxIssueURLLength caps pre-filled GitHub issue creation URLs so browsers
	// and GitHub do not reject overly long query strings.
	MaxIssueURLLength = 6000

	githubAPIVersion    = "2022-11-28"
	defaultUserAgent    = "toolsusy-errorreport"
	defaultHTTPTimeout  = 15 * time.Second
	maxAPIResponseBytes = 1 << 20
	maxTitleLength      = 120
)

// FormatMarkdown renders a sanitized, agent-friendly Markdown error report
// suitable for one-click Copy report or a GitHub issue body.
func FormatMarkdown(report Report) string {
	return formatMarkdownWithLimits(report, maxStackLength, maxLogTailLines)
}

func formatMarkdownWithLimits(report Report, stackLimit, logLinesLimit int) string {
	r := sanitizeReportForOutput(report)

	var b strings.Builder
	b.WriteString("## Summary\n\n")
	b.WriteString("- **Area**: `")
	b.WriteString(fallbackString(r.Area, "unknown"))
	b.WriteString("`\n")
	if r.Target != "" {
		b.WriteString("- **Target**: `")
		b.WriteString(r.Target)
		b.WriteString("`\n")
	}
	b.WriteString("- **App version**: `")
	b.WriteString(fallbackString(r.AppVersion, "dev"))
	b.WriteString("`\n")
	b.WriteString("- **OS/Arch**: `")
	b.WriteString(fallbackString(r.OS, "unknown"))
	b.WriteByte('/')
	b.WriteString(fallbackString(r.Arch, "unknown"))
	b.WriteString("`\n")
	if !r.OccurredAt.IsZero() {
		b.WriteString("- **Occurred at**: `")
		b.WriteString(r.OccurredAt.UTC().Format(time.RFC3339))
		b.WriteString("`\n")
	}

	b.WriteString("\n## Error\n\n```text\n")
	b.WriteString(fallbackString(r.Message, "unexpected error"))
	b.WriteString("\n```\n")

	if len(r.Context) > 0 {
		b.WriteString("\n## Context\n\n")
		keys := make([]string, 0, len(r.Context))
		for k := range r.Context {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			b.WriteString("- **")
			b.WriteString(k)
			b.WriteString("**: `")
			b.WriteString(r.Context[k])
			b.WriteString("`\n")
		}
	}

	if len(r.WhereToLook) > 0 {
		b.WriteString("\n## Where to look\n\n")
		for _, loc := range r.WhereToLook {
			if loc == "" {
				continue
			}
			b.WriteString("- `")
			b.WriteString(loc)
			b.WriteString("`\n")
		}
	}

	if r.Stack != "" && stackLimit > 0 {
		b.WriteString("\n## Stack trace\n\n```text\n")
		b.WriteString(truncateString(r.Stack, stackLimit))
		b.WriteString("\n```\n")
	}

	if len(r.LogTail) > 0 && logLinesLimit > 0 {
		lines := r.LogTail
		if len(lines) > logLinesLimit {
			lines = lines[len(lines)-logLinesLimit:]
		}
		b.WriteString("\n## Sanitized log tail\n\n```text\n")
		b.WriteString(strings.Join(lines, "\n"))
		b.WriteString("\n```\n")
	}

	fp := r.Fingerprint
	if fp == "" {
		fp = Fingerprint(r.Area, r.Target, r.Message)
	}
	b.WriteString("\n")
	b.WriteString(FingerprintMarker(fp))
	b.WriteByte('\n')

	return b.String()
}

// BuildIssueURL builds a bounded-length pre-filled GitHub new-issue URL for
// report in repo (defaulting to DefaultRepo) labelled auto-report.
func BuildIssueURL(repo string, report Report) string {
	repo = strings.Trim(strings.TrimSpace(repo), "/")
	if repo == "" {
		repo = DefaultRepo
	}

	r := sanitizeReportForOutput(report)
	title := issueTitle(r)
	base := "https://github.com/" + repo + "/issues/new?"

	build := func(body string) string {
		params := url.Values{}
		params.Set("labels", DefaultIssueLabel)
		params.Set("title", title)
		params.Set("body", body)
		return base + params.Encode()
	}

	if u := build(FormatMarkdown(r)); len(u) <= MaxIssueURLLength {
		return u
	}

	// Progressively shrink stack and log tail while keeping metadata and marker.
	attempts := [][2]int{
		{2000, 15},
		{800, 8},
		{400, 4},
		{0, 0},
	}
	for _, lim := range attempts {
		body := formatMarkdownWithLimits(r, lim[0], lim[1])
		if u := build(body); len(u) <= MaxIssueURLLength {
			return u
		}
	}

	fp := r.Fingerprint
	if fp == "" {
		fp = Fingerprint(r.Area, r.Target, r.Message)
	}
	minimal := fmt.Sprintf(
		"## Summary\n\n- **Area**: `%s`\n- **App version**: `%s`\n- **OS/Arch**: `%s/%s`\n\n"+
			"## Error\n\n```text\n%s\n```\n\n"+
			"_Report truncated to fit URL length; use Copy report for full details._\n\n%s\n",
		fallbackString(r.Area, "unknown"),
		fallbackString(r.AppVersion, "dev"),
		fallbackString(r.OS, "unknown"),
		fallbackString(r.Arch, "unknown"),
		truncateString(fallbackString(r.Message, "unexpected error"), 300),
		FingerprintMarker(fp),
	)
	return build(minimal)
}

func issueTitle(r Report) string {
	if r.Title != "" {
		return truncateSingleLine(r.Title, maxTitleLength)
	}
	prefix := "[" + fallbackString(r.Area, "error") + "]"
	if r.Target != "" {
		prefix += " " + r.Target + ":"
	}
	msg := firstNonEmptyLine(r.Message)
	if msg == "" {
		msg = "unexpected error"
	}
	return truncateSingleLine(prefix+" "+msg, maxTitleLength)
}

func firstNonEmptyLine(s string) string {
	for line := range strings.SplitSeq(s, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func truncateSingleLine(s string, maxLen int) string {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " "))
	if len(s) <= maxLen {
		return s
	}
	return strings.TrimSpace(s[:maxLen-3]) + "..."
}

func fallbackString(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

func sanitizeReportForOutput(r Report) Report {
	cp := cloneReport(r)
	cp.Area = Sanitize(cp.Area)
	cp.Target = Sanitize(cp.Target)
	cp.Title = Sanitize(cp.Title)
	cp.Message = Sanitize(cp.Message)
	cp.AppVersion = Sanitize(cp.AppVersion)
	cp.Context = SanitizeMap(cp.Context)
	cp.WhereToLook = SanitizeLines(cp.WhereToLook)
	cp.LogTail = SanitizeLines(cp.LogTail)
	cp.Stack = Sanitize(cp.Stack)
	return cp
}

// GitHubConfig configures a GitHubClient.
type GitHubConfig struct {
	Repo          string
	BaseURL       string
	HTTPClient    *http.Client
	UserAgent     string
	Token         string
	TokenProvider func() (string, error)
}

// SubmitResult describes the outcome of submitting a report to GitHub.
type SubmitResult struct {
	IssueNumber int    `json:"issue_number"`
	IssueURL    string `json:"issue_url"`
	Created     bool   `json:"created"`
	Commented   bool   `json:"commented"`
}

// GitHubClient interacts with the GitHub REST API to test tokens and
// deduplicate/submit auto-report issues.
type GitHubClient struct {
	owner         string
	repo          string
	baseURL       string
	httpClient    *http.Client
	userAgent     string
	tokenProvider func() (string, error)
}

// NewGitHubClient constructs a GitHubClient from cfg.
func NewGitHubClient(cfg GitHubConfig) (*GitHubClient, error) {
	fullRepo := strings.Trim(strings.TrimSpace(cfg.Repo), "/")
	if fullRepo == "" {
		fullRepo = DefaultRepo
	}
	owner, name, ok := strings.Cut(fullRepo, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return nil, fmt.Errorf("errorreport: invalid github repo %q", fullRepo)
	}

	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = DefaultGitHubAPIBaseURL
	}
	parsedBase, err := url.Parse(baseURL)
	if err != nil || (parsedBase.Scheme != "https" && parsedBase.Scheme != "http") || parsedBase.Host == "" {
		return nil, fmt.Errorf("errorreport: invalid github base url %q", baseURL)
	}

	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: defaultHTTPTimeout}
	}

	ua := strings.TrimSpace(cfg.UserAgent)
	if ua == "" {
		ua = defaultUserAgent
	}

	provider := cfg.TokenProvider
	if provider == nil && strings.TrimSpace(cfg.Token) != "" {
		staticToken := strings.TrimSpace(cfg.Token)
		provider = func() (string, error) {
			return staticToken, nil
		}
	}
	if provider == nil {
		provider = func() (string, error) {
			return "", ErrNoToken
		}
	}

	return &GitHubClient{
		owner:         owner,
		repo:          name,
		baseURL:       baseURL,
		httpClient:    client,
		userAgent:     ua,
		tokenProvider: provider,
	}, nil
}

// TestToken verifies that the configured GitHub token can read the target
// repository without creating or modifying any issue.
func (c *GitHubClient) TestToken(ctx context.Context) error {
	tok, err := c.tokenProvider()
	if err != nil {
		return err
	}

	endpoint := c.baseURL + "/repos/" + url.PathEscape(c.owner) + "/" + url.PathEscape(c.repo)
	req, err := c.newRequest(ctx, http.MethodGet, endpoint, tok, nil)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("errorreport: github test token request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxAPIResponseBytes))

	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized:
		return errors.New("errorreport: github token was rejected (401 unauthorized)")
	case http.StatusForbidden:
		return errors.New("errorreport: github token lacks repository access (403 forbidden)")
	case http.StatusNotFound:
		return errors.New("errorreport: github repository not found or token lacks access (404)")
	default:
		return fmt.Errorf("errorreport: github api returned status %d", resp.StatusCode)
	}
}

// SubmitReport searches open auto-report issues for the report's fingerprint
// marker and either posts a deduplicated comment on the matching issue or
// creates a new issue labelled auto-report.
func (c *GitHubClient) SubmitReport(ctx context.Context, report Report) (SubmitResult, error) {
	tok, err := c.tokenProvider()
	if err != nil {
		return SubmitResult{}, err
	}

	r := sanitizeReportForOutput(report)
	if r.Fingerprint == "" {
		r.Fingerprint = Fingerprint(r.Area, r.Target, r.Message)
	}

	existing, found, err := c.findOpenIssueByFingerprint(ctx, tok, r.Fingerprint)
	if err != nil {
		return SubmitResult{}, err
	}
	if found {
		if err := c.createIssueComment(ctx, tok, existing.Number, formatDuplicateComment(r)); err != nil {
			return SubmitResult{}, err
		}
		return SubmitResult{
			IssueNumber: existing.Number,
			IssueURL:    existing.HTMLURL,
			Commented:   true,
		}, nil
	}

	created, err := c.createIssue(ctx, tok, r)
	if err != nil {
		return SubmitResult{}, err
	}
	return SubmitResult{
		IssueNumber: created.Number,
		IssueURL:    created.HTMLURL,
		Created:     true,
	}, nil
}

type githubIssue struct {
	Number  int    `json:"number"`
	HTMLURL string `json:"html_url"`
	Body    string `json:"body"`
}

type githubSearchResponse struct {
	Items []githubIssue `json:"items"`
}

func (c *GitHubClient) findOpenIssueByFingerprint(
	ctx context.Context,
	token string,
	fp string,
) (githubIssue, bool, error) {
	q := fmt.Sprintf(
		`repo:%s/%s is:issue is:open label:%s "toolsusy-fp:%s"`,
		c.owner,
		c.repo,
		DefaultIssueLabel,
		fp,
	)
	params := url.Values{}
	params.Set("q", q)
	params.Set("per_page", "5")

	endpoint := c.baseURL + "/search/issues?" + params.Encode()
	req, err := c.newRequest(ctx, http.MethodGet, endpoint, token, nil)
	if err != nil {
		return githubIssue{}, false, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return githubIssue{}, false, fmt.Errorf("errorreport: github search issues failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes))
	if err != nil {
		return githubIssue{}, false, fmt.Errorf("errorreport: read search response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return githubIssue{}, false, fmt.Errorf("errorreport: github search returned status %d", resp.StatusCode)
	}

	var searchResp githubSearchResponse
	if err := json.Unmarshal(bodyBytes, &searchResp); err != nil {
		return githubIssue{}, false, fmt.Errorf("errorreport: decode search response: %w", err)
	}
	if len(searchResp.Items) == 0 {
		return githubIssue{}, false, nil
	}

	marker := FingerprintMarker(fp)
	for _, item := range searchResp.Items {
		if strings.Contains(item.Body, marker) {
			return item, true, nil
		}
	}
	return searchResp.Items[0], true, nil
}

type createIssuePayload struct {
	Title  string   `json:"title"`
	Body   string   `json:"body"`
	Labels []string `json:"labels"`
}

func (c *GitHubClient) createIssue(ctx context.Context, token string, report Report) (githubIssue, error) {
	payload := createIssuePayload{
		Title:  issueTitle(report),
		Body:   FormatMarkdown(report),
		Labels: []string{DefaultIssueLabel},
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return githubIssue{}, fmt.Errorf("errorreport: encode issue payload: %w", err)
	}

	endpoint := c.baseURL + "/repos/" + url.PathEscape(c.owner) + "/" + url.PathEscape(c.repo) + "/issues"
	req, err := c.newRequest(ctx, http.MethodPost, endpoint, token, bytes.NewReader(encoded))
	if err != nil {
		return githubIssue{}, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return githubIssue{}, fmt.Errorf("errorreport: github create issue failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes))
	if err != nil {
		return githubIssue{}, fmt.Errorf("errorreport: read create issue response: %w", err)
	}
	if resp.StatusCode != http.StatusCreated {
		return githubIssue{}, fmt.Errorf("errorreport: github create issue returned status %d", resp.StatusCode)
	}

	var created githubIssue
	if err := json.Unmarshal(bodyBytes, &created); err != nil {
		return githubIssue{}, fmt.Errorf("errorreport: decode create issue response: %w", err)
	}
	return created, nil
}

type createCommentPayload struct {
	Body string `json:"body"`
}

func (c *GitHubClient) createIssueComment(
	ctx context.Context,
	token string,
	issueNumber int,
	body string,
) error {
	encoded, err := json.Marshal(createCommentPayload{Body: body})
	if err != nil {
		return fmt.Errorf("errorreport: encode comment payload: %w", err)
	}

	endpoint := c.baseURL + "/repos/" + url.PathEscape(c.owner) + "/" + url.PathEscape(c.repo) +
		"/issues/" + strconv.Itoa(issueNumber) + "/comments"
	req, err := c.newRequest(ctx, http.MethodPost, endpoint, token, bytes.NewReader(encoded))
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("errorreport: github comment failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxAPIResponseBytes))
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("errorreport: github comment returned status %d", resp.StatusCode)
	}
	return nil
}

func (c *GitHubClient) newRequest(
	ctx context.Context,
	method string,
	endpoint string,
	token string,
	body io.Reader,
) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("errorreport: build github request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", githubAPIVersion)
	req.Header.Set("User-Agent", c.userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func formatDuplicateComment(r Report) string {
	var b strings.Builder
	b.WriteString("Another occurrence of this error was reported.\n\n")
	b.WriteString("- **App version**: `")
	b.WriteString(fallbackString(r.AppVersion, "dev"))
	b.WriteString("`\n")
	b.WriteString("- **OS/Arch**: `")
	b.WriteString(fallbackString(r.OS, "unknown"))
	b.WriteByte('/')
	b.WriteString(fallbackString(r.Arch, "unknown"))
	b.WriteString("`\n")
	if !r.OccurredAt.IsZero() {
		b.WriteString("- **Occurred at**: `")
		b.WriteString(r.OccurredAt.UTC().Format(time.RFC3339))
		b.WriteString("`\n")
	}
	b.WriteString("\n```text\n")
	b.WriteString(fallbackString(r.Message, "unexpected error"))
	b.WriteString("\n```\n\n")
	b.WriteString(FingerprintMarker(r.Fingerprint))
	b.WriteByte('\n')
	return b.String()
}
