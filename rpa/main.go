// Command rpa is Toolsusy's QA robot: it builds the native desktop app, opens
// its real window on a throwaway data directory, and uses it as a person would,
// through the names a screen reader gets. It is run by hand:
//
//	go run ./rpa
//
// It never touches the user's data, accounts or credential store.
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	startTimeout = 60 * time.Second
	stepTimeout  = 15 * time.Second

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
	defer func() { err = errors.Join(err, os.RemoveAll(sandbox)) }()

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

	log, err := os.Create(filepath.Join(out, "app.log"))
	if err != nil {
		return err
	}
	defer log.Close()

	addr, err := freeAddress()
	if err != nil {
		return err
	}

	ctx, stop := context.WithCancel(context.Background())
	app := exec.CommandContext(ctx, exe)
	app.Dir, app.Stdout, app.Stderr = sandbox, log, log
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

	// The app is killed once the scenarios are over, so how it ended is not
	// part of the verdict.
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

	// Local loopback server for offline API Client RPA testing.
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"method": req.Method,
			"path":   req.URL.Path,
			"app":    "toolsusy-rpa",
		})
	}))
	defer apiSrv.Close()
	r.apiURL = apiSrv.URL

	if err := r.waitVisible(); err != nil {
		return err
	}

	report := qaReport{
		StartedAt: time.Now().Format(time.RFC3339),
		OutDir:    out,
		Scenarios: make([]qaScenarioResult, 0, len(scenarios)),
	}

	var runErr error
	for _, s := range scenarios {
		start := time.Now()
		err := s.run(r)
		dur := time.Since(start)
		rec := qaScenarioResult{
			Name:       s.name,
			Passed:     err == nil,
			DurationMS: dur.Milliseconds(),
		}
		if err != nil {
			rec.Error = err.Error()
			_ = r.capture("failed-" + s.name)
			report.Scenarios = append(report.Scenarios, rec)
			report.Failed++
			runErr = fmt.Errorf("%s: %w (see %s)", s.name, err, out)
			break
		}

		report.Scenarios = append(report.Scenarios, rec)
		report.Passed++
		fmt.Printf("ok   %-16s (%d ms)\n", s.name, dur.Milliseconds())
	}

	report.Total = len(scenarios)
	report.FinishedAt = time.Now().Format(time.RFC3339)
	_ = writeQAReport(out, report)

	if runErr != nil {
		return runErr
	}

	fmt.Println("QA report in", filepath.Join(out, "report.md"))
	fmt.Println("screenshots in", out)

	return nil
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
	conn net.Conn
	dec  *json.Decoder
	out  string
	// dir is the throwaway folder, where the files to convert are.
	dir    string
	apiURL string
	id     int
}

type qaScenarioResult struct {
	Name       string `json:"name"`
	Passed     bool   `json:"passed"`
	DurationMS int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

type qaReport struct {
	StartedAt  string             `json:"started_at"`
	FinishedAt string             `json:"finished_at"`
	OutDir     string             `json:"out_dir"`
	Total      int                `json:"total"`
	Passed     int                `json:"passed"`
	Failed     int                `json:"failed"`
	Scenarios  []qaScenarioResult `json:"scenarios"`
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
	fmt.Fprintf(&b, "- **Result:** %d/%d passed (%d failed)\n\n", rep.Passed, rep.Total, rep.Failed)
	fmt.Fprintf(&b, "## Checklist\n\n")
	for _, sc := range rep.Scenarios {
		box := "x"
		if !sc.Passed {
			box = " "
		}

		fmt.Fprintf(&b, "- [%s] **%s** (%d ms)", box, sc.Name, sc.DurationMS)
		if sc.Error != "" {
			fmt.Fprintf(&b, " — FAIL: %s", sc.Error)
		}

		b.WriteByte('\n')
	}

	return os.WriteFile(filepath.Join(out, "report.md"), []byte(b.String()), 0o600)
}

// process is the running app: done closes when it ends, err says how.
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

// waitVisible waits for the window to be on the screen: before that it has no
// size to capture.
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
	ID     string   `json:"id"`
	Role   string   `json:"role"`
	Label  string   `json:"label"`
	States []string `json:"states"`
}

func (r *robot) tree() ([]node, error) {
	var t struct {
		Nodes []node `json:"nodes"`
	}

	return t.Nodes, r.call("tree", map[string]any{}, &t)
}

// find waits for the element with role and label. An empty role is any role.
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

		time.Sleep(100 * time.Millisecond)
	}
}

func names(nodes []node) string {
	var out []string

	for _, n := range nodes {
		if n.Label != "" {
			out = append(out, n.Role+" "+n.Label)
		}
	}

	return strings.Join(out[:min(len(out), 40)], ", ")
}

func (r *robot) press(label string) error {
	n, err := r.find("button", label)
	if err != nil {
		return err
	}

	return r.call("act", map[string]any{"id": n.ID, "action": "press"}, nil)
}

// pressAny clicks the first accessible element with label regardless of role
// (for segmented controls, radio options, tabs, or custom buttons).
func (r *robot) pressAny(label string) error {
	n, err := r.find("", label)
	if err != nil {
		return err
	}

	return r.call("act", map[string]any{"id": n.ID, "action": "press"}, nil)
}

// absent asserts that no node currently carries label on screen.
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

	return nil
}

func (r *robot) fill(label, text string) error {
	n, err := r.find("textField", label)
	if err != nil {
		return err
	}

	return r.call("act", map[string]any{"id": n.ID, "action": "setValue", "text": text}, nil)
}

// write sets the text of a field or a text area by its name.
func (r *robot) write(label, text string) error {
	n, err := r.find("", label)
	if err != nil {
		return err
	}

	return r.call("act", map[string]any{"id": n.ID, "action": "setValue", "text": text}, nil)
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
