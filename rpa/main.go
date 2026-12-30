// Command rpa is Toolsusy's exhaustive QA robot: it builds the native desktop
// app, opens its real window on a throwaway data directory, and exercises 100%
// of routes, forms, inputs, toggles, selectors, buttons, keyboard shortcuts,
// and feature workflows through the native accessibility tree and input bridge.
//
//	go run ./rpa
//
// It never touches the user's data, accounts, credential store, or internet.
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

const (
	startTimeout = 60 * time.Second
	stepTimeout  = 20 * time.Second

	robotName     = "robot"
	robotEmail    = "robot@example.com"
	robotPassword = "Correct-Horse-Battery-9"
)

func main() {
	out := flag.String("out", filepath.Join("rpa", "logs"), "folder of the screenshots and the app log")
	flag.Parse()

	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL", err)
		os.Exit(1)
	}
}

func run(out string) (err error) {
	out = filepath.Join(out, time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(out, 0o750); err != nil {
		return err
	}

	sandbox, err := os.MkdirTemp("", "toolsusy-rpa-")
	if err != nil {
		return err
	}
	defer func() {
		// Windows briefly holds a file lock on the child executable right after
		// Kill(); retry a few times before ignoring best-effort temp cleanup.
		for range 10 {
			if rmErr := os.RemoveAll(sandbox); rmErr == nil || os.IsNotExist(rmErr) {
				return
			}
			time.Sleep(150 * time.Millisecond)
		}
	}()

	exe := filepath.Join(sandbox, "toolsusy-desktop")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}

	fmt.Println("building the app")

	build := exec.CommandContext(
		context.Background(),
		"go",
		"build",
		"-tags",
		"rpa",
		"-o",
		exe,
		"./cmd/desktop",
	)
	if b, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("build: %w\n%s", err, b)
	}

	logFile, err := os.Create(filepath.Join(out, "app.log"))
	if err != nil {
		return err
	}
	defer logFile.Close()

	addr, err := freeAddress()
	if err != nil {
		return err
	}

	ctx, stop := context.WithCancel(context.Background())
	app := exec.CommandContext(ctx, exe)
	app.Dir, app.Stdout, app.Stderr = sandbox, logFile, logFile
	app.Env = sandboxEnv(sandbox, addr)

	if err := app.Start(); err != nil {
		stop()
		return err
	}

	ended := &process{done: make(chan struct{})}

	go func() {
		ended.err = app.Wait()
		close(ended.done)
	}()

	defer func() {
		stop()
		<-ended.done
	}()

	r, err := connect(addr, out, ended)
	if err != nil {
		return err
	}
	defer r.conn.Close()

	r.dir = sandbox
	if err := writeSeeds(sandbox); err != nil {
		return err
	}

	mocks, err := startMockServers()
	if err != nil {
		return fmt.Errorf("mock servers: %w", err)
	}
	defer mocks.Close()

	r.mocks = mocks

	if err := r.waitVisible(); err != nil {
		return err
	}

	engines := detectEngines()
	report := qaReport{
		StartedAt: time.Now().Format(time.RFC3339),
		OutDir:    out,
		Engines:   engines,
		Scenarios: make([]qaScenarioResult, 0, len(scenarios)),
	}

	var runErr error
	for _, s := range scenarios {
		start := time.Now()
		r.checks = 0
		err := s.run(r)
		dur := time.Since(start)
		rec := qaScenarioResult{
			Name:       s.name,
			Passed:     err == nil,
			Checks:     r.checks,
			DurationMS: dur.Milliseconds(),
		}
		if err != nil {
			rec.Error = err.Error()
			_ = r.capture("failed-" + s.name)
			report.Scenarios = append(report.Scenarios, rec)
			report.Failed++
			report.TotalChecks += r.checks
			runErr = fmt.Errorf("%s: %w (see %s)", s.name, err, out)
			break
		}

		report.Scenarios = append(report.Scenarios, rec)
		report.Passed++
		report.TotalChecks += r.checks
		fmt.Printf("ok   %-26s (%3d checks, %4d ms)\n", s.name, r.checks, dur.Milliseconds())
	}

	report.Total = len(scenarios)
	report.FinishedAt = time.Now().Format(time.RFC3339)
	_ = writeQAReport(out, report)

	if runErr != nil {
		return runErr
	}

	fmt.Printf("PASS %d/%d scenarios (%d checks)\n", report.Passed, report.Total, report.TotalChecks)
	fmt.Println("QA report in", filepath.Join(out, "report.md"))
	fmt.Println("screenshots in", out)

	return nil
}

func detectEngines() map[string]bool {
	bins := []string{
		"qpdf", "vips", "vtracer", "gs", "pdftoppm", "pdftotext",
		"soffice", "ocrmypdf",
	}
	out := make(map[string]bool, len(bins))
	for _, b := range bins {
		_, err := exec.LookPath(b)
		out[b] = err == nil
	}

	return out
}

func hasEngine(bin string) bool {
	_, err := exec.LookPath(bin)

	return err == nil
}

// sandboxEnv points every per-user directory of the app inside dir.
func sandboxEnv(dir, addr string) []string {
	var env []string

	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		name = strings.ToUpper(name)

		if strings.HasPrefix(name, "TOOLSUSY_") || strings.HasPrefix(name, "TRANSYLO_") ||
			strings.HasPrefix(name, "VUKEM_") || name == "DATABASE_URL" ||
			name == "APP_KEY" {
			continue
		}

		env = append(env, kv)
	}

	return append(env,
		"APPDATA="+filepath.Join(dir, "config"), "LOCALAPPDATA="+filepath.Join(dir, "local"),
		"XDG_CONFIG_HOME="+filepath.Join(dir, "config"), "HOME="+dir, "USERPROFILE="+dir,
		"MYGO_AUTOMATION=tcp:"+addr)
}

func freeAddress() (string, error) {
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()

	return l.Addr().String(), nil
}

type robot struct {
	conn   net.Conn
	dec    *json.Decoder
	out    string
	dir    string
	mocks  *mockServers
	id     int
	checks int
}

type qaScenarioResult struct {
	Name       string `json:"name"`
	Passed     bool   `json:"passed"`
	Checks     int    `json:"checks"`
	DurationMS int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

type qaReport struct {
	StartedAt   string             `json:"started_at"`
	FinishedAt  string             `json:"finished_at"`
	OutDir      string             `json:"out_dir"`
	Total       int                `json:"total"`
	Passed      int                `json:"passed"`
	Failed      int                `json:"failed"`
	TotalChecks int                `json:"total_checks"`
	Engines     map[string]bool    `json:"engines"`
	Scenarios   []qaScenarioResult `json:"scenarios"`
}

func writeQAReport(out string, rep qaReport) error {
	raw, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}

	if err := os.WriteFile(filepath.Join(out, "report.json"), raw, 0o600); err != nil {
		return err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Toolsusy Desktop RPA QA Report\n\n")
	fmt.Fprintf(&b, "- **Started:** %s\n", rep.StartedAt)
	fmt.Fprintf(&b, "- **Finished:** %s\n", rep.FinishedAt)
	fmt.Fprintf(
		&b,
		"- **Result:** %d/%d scenarios passed (%d failed, %d total UI checks)\n\n",
		rep.Passed, rep.Total, rep.Failed, rep.TotalChecks,
	)

	fmt.Fprintf(&b, "## Local Engine Inventory\n\n")
	keys := make([]string, 0, len(rep.Engines))
	for k := range rep.Engines {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		status := "missing (UI + guard tested)"
		if rep.Engines[k] {
			status = "installed (end-to-end executed)"
		}
		fmt.Fprintf(&b, "- `%s`: %s\n", k, status)
	}

	fmt.Fprintf(&b, "\n## Scenario Checklist\n\n")
	for _, sc := range rep.Scenarios {
		box := "x"
		if !sc.Passed {
			box = " "
		}

		fmt.Fprintf(&b, "- [%s] **%s** (%d checks, %d ms)", box, sc.Name, sc.Checks, sc.DurationMS)
		if sc.Error != "" {
			fmt.Fprintf(&b, " — FAIL: %s", sc.Error)
		}

		b.WriteByte('\n')
	}

	return os.WriteFile(filepath.Join(out, "report.md"), []byte(b.String()), 0o600)
}

type process struct {
	done chan struct{}
	err  error
}

func connect(addr, out string, app *process) (*robot, error) {
	deadline := time.Now().Add(startTimeout)

	for {
		select {
		case <-app.done:
			return nil, fmt.Errorf("the app ended before its window opened: %w (see app.log)", app.err)
		default:
		}

		conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(context.Background(), "tcp", addr)
		if err == nil {
			return &robot{conn: conn, dec: json.NewDecoder(conn), out: out}, nil
		}

		if time.Now().After(deadline) {
			return nil, fmt.Errorf("the app did not open: %w", err)
		}

		time.Sleep(200 * time.Millisecond)
	}
}

func (r *robot) call(method string, params map[string]any, result any) error {
	r.id++

	if err := r.conn.SetDeadline(time.Now().Add(stepTimeout)); err != nil {
		return err
	}

	if err := json.NewEncoder(r.conn).
		Encode(map[string]any{"id": r.id, "method": method, "params": params}); err != nil {
		return err
	}

	var reply struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := r.dec.Decode(&reply); err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}

	if reply.Error != nil {
		return fmt.Errorf("%s: %s: %s", method, reply.Error.Code, reply.Error.Message)
	}

	if result == nil {
		return nil
	}

	return json.Unmarshal(reply.Result, result)
}

func (r *robot) waitVisible() error {
	var last string

	for deadline := time.Now().Add(stepTimeout); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		var w struct {
			Windows []struct {
				Visible       bool `json:"visible"`
				ContentBounds struct {
					Width, Height float64
				} `json:"contentBounds"`
			} `json:"windows"`
		}
		if err := r.call("windows", nil, &w); err != nil {
			return err
		}

		if len(w.Windows) > 0 && w.Windows[0].Visible && w.Windows[0].ContentBounds.Width > 0 {
			return nil
		}

		last = fmt.Sprintf("%+v", w.Windows)
	}

	return fmt.Errorf("the window never became visible: %s", last)
}

type node struct {
	ID      string   `json:"id"`
	Role    string   `json:"role"`
	Label   string   `json:"label"`
	Value   string   `json:"value"`
	States  []string `json:"states"`
	Actions []string `json:"actions"`
}

func (r *robot) tree() ([]node, error) {
	var t struct {
		Nodes []node `json:"nodes"`
	}

	return t.Nodes, r.call("tree", map[string]any{}, &t)
}

func (r *robot) find(role, label string) (node, error) {
	deadline := time.Now().Add(stepTimeout)

	for {
		nodes, err := r.tree()
		if err != nil {
			return node{}, err
		}

		for _, n := range nodes {
			if n.Label == label && (role == "" || n.Role == role) {
				return n, nil
			}
		}

		if time.Now().After(deadline) {
			return node{}, fmt.Errorf("no %s %q on the screen, which has: %s", role, label, names(nodes))
		}

		time.Sleep(80 * time.Millisecond)
	}
}

func (r *robot) findContains(role, substr string) (node, error) {
	deadline := time.Now().Add(stepTimeout)

	for {
		nodes, err := r.tree()
		if err != nil {
			return node{}, err
		}

		for _, n := range nodes {
			if (role == "" || n.Role == role) &&
				(strings.Contains(n.Label, substr) || strings.Contains(n.Value, substr)) {
				return n, nil
			}
		}

		if time.Now().After(deadline) {
			return node{}, fmt.Errorf("no %s containing %q on screen, which has: %s", role, substr, names(nodes))
		}

		time.Sleep(80 * time.Millisecond)
	}
}

func (r *robot) findNth(role, label string, idx int) (node, error) {
	deadline := time.Now().Add(stepTimeout)

	for {
		nodes, err := r.tree()
		if err != nil {
			return node{}, err
		}

		seen := 0
		for _, n := range nodes {
			if n.Label == label && (role == "" || n.Role == role) {
				if seen == idx {
					return n, nil
				}
				seen++
			}
		}

		if time.Now().After(deadline) {
			return node{}, fmt.Errorf("no %s %q #%d on screen, which has: %s", role, label, idx, names(nodes))
		}

		time.Sleep(80 * time.Millisecond)
	}
}

func names(nodes []node) string {
	var out []string

	for _, n := range nodes {
		if n.Label != "" {
			out = append(out, n.Role+":"+n.Label)
		}
	}

	return strings.Join(out[:min(len(out), 50)], ", ")
}

func (r *robot) act(id, action string, extra map[string]any) error {
	params := map[string]any{"id": id, "action": action}
	maps.Copy(params, extra)

	r.checks++

	return r.call("act", params, nil)
}

func (r *robot) findActionable(label, action string) (node, error) {
	deadline := time.Now().Add(stepTimeout)

	for {
		nodes, err := r.tree()
		if err != nil {
			return node{}, err
		}

		for _, n := range nodes {
			if n.Label == label &&
				(action == "" || slices.Contains(n.Actions, action)) {
				return n, nil
			}
		}

		if time.Now().After(deadline) {
			return node{}, fmt.Errorf(
				"no %q (action %q) on the screen, which has: %s",
				label,
				action,
				names(nodes),
			)
		}

		time.Sleep(80 * time.Millisecond)
	}
}

func (r *robot) press(label string) error {
	n, err := r.find("button", label)
	if err != nil {
		return err
	}

	return r.act(n.ID, "press", nil)
}

func (r *robot) pressAny(label string) error {
	n, err := r.findActionable(label, "press")
	if err != nil {
		return err
	}

	return r.act(n.ID, "press", nil)
}

func (r *robot) pressRole(role, label string) error {
	n, err := r.find(role, label)
	if err != nil {
		return err
	}

	return r.act(n.ID, "press", nil)
}

func (r *robot) pressNth(role, label string, idx int) error {
	n, err := r.findNth(role, label, idx)
	if err != nil {
		return err
	}

	return r.act(n.ID, "press", nil)
}

func (r *robot) increment(label string) error {
	n, err := r.findActionable(label, "increment")
	if err != nil {
		return err
	}

	return r.act(n.ID, "increment", nil)
}

func (r *robot) decrement(label string) error {
	n, err := r.findActionable(label, "decrement")
	if err != nil {
		return err
	}

	return r.act(n.ID, "decrement", nil)
}

// selectOption opens a MyGo ui.Select popup and chooses optionLabel.
func (r *robot) selectOption(selectLabel, optionLabel string) error {
	n, err := r.find("popUpButton", selectLabel)
	if err != nil {
		return err
	}

	if err := r.act(n.ID, "press", nil); err != nil {
		return err
	}

	opt, err := r.findActionable(optionLabel, "press")
	if err != nil {
		return err
	}

	return r.act(opt.ID, "press", nil)
}

func (r *robot) sendKey(key string) error {
	r.checks++

	return r.call("input", map[string]any{
		"events": []map[string]any{
			{"type": "key", "key": key},
		},
	}, nil)
}

func (r *robot) absent(label string) error {
	nodes, err := r.tree()
	if err != nil {
		return err
	}

	for _, n := range nodes {
		if n.Label == label {
			return fmt.Errorf("unexpected element %q present on screen", label)
		}
	}

	r.checks++

	return nil
}

func (r *robot) assertDisabled(role, label string, want bool) error {
	deadline := time.Now().Add(stepTimeout)
	for {
		n, err := r.find(role, label)
		if err != nil {
			return err
		}

		got := slices.Contains(n.States, "disabled")
		if got == want {
			r.checks++
			return nil
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("%s %q disabled=%v, want %v", role, label, got, want)
		}

		time.Sleep(80 * time.Millisecond)
	}
}

func (r *robot) fill(label, text string) error {
	n, err := r.find("textField", label)
	if err != nil {
		return err
	}

	return r.act(n.ID, "setValue", map[string]any{"text": text})
}

func (r *robot) write(label, text string) error {
	n, err := r.find("", label)
	if err != nil {
		return err
	}

	return r.act(n.ID, "setValue", map[string]any{"text": text})
}

func (r *robot) see(label string) error {
	_, err := r.find("", label)
	if err == nil {
		r.checks++
	}

	return err
}

func (r *robot) seeContains(substr string) error {
	_, err := r.findContains("", substr)
	if err == nil {
		r.checks++
	}

	return err
}

func (r *robot) capture(name string) error {
	var shot struct {
		PNG string `json:"png"`
	}
	if err := r.call("capture", map[string]any{}, &shot); err != nil {
		return err
	}

	b, err := base64.StdEncoding.DecodeString(shot.PNG)
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(r.out, name+".png"), b, 0o600)
}
