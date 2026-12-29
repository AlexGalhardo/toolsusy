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

	if err := r.waitVisible(); err != nil {
		return err
	}

	for _, s := range scenarios {
		if err := s.run(r); err != nil {
			_ = r.capture("failed-" + s.name)
			return fmt.Errorf("%s: %w (see %s)", s.name, err, out)
		}

		fmt.Println("ok  ", s.name)
	}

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
	dir string
	id  int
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
