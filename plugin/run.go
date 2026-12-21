package plugin

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ExpandedStep is one command after variable expansion.
type ExpandedStep struct {
	Command string
	Args    []string
}

// ExpandedRun is one plugin invocation after expansion.
type ExpandedRun struct {
	Plugin Plugin
	Steps  []ExpandedStep
	Env    map[string]string
	Rows   int
	RowKey string
}

// LookPathFunc looks up a command on PATH.
type LookPathFunc func(string) (string, error)

// SuspendFunc hands the terminal to fn and resumes afterwards.
type SuspendFunc func(func())

// Runner executes plugins.
type Runner struct {
	LookPath LookPathFunc
	Suspend  SuspendFunc
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
}

func (r Runner) lookPath(name string) (string, error) {
	if r.LookPath != nil {
		return r.LookPath(name)
	}
	return exec.LookPath(name)
}

// CheckCommands reports the first command that is not on PATH.
func (r Runner) CheckCommands(p Plugin) error {
	for _, st := range p.StepList() {
		if _, err := r.lookPath(st.Command); err != nil {
			return fmt.Errorf("%s needs the %s CLI on PATH", FormatChord(p.ShortCut), st.Command)
		}
	}
	return nil
}

// PrepareWorkDir creates $WORKDIR with mode 0700.
func PrepareWorkDir() (string, error) {
	dir, err := os.MkdirTemp("", WorkDirPrefix)
	if err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

// CleanupWorkDirs removes leftover plugin work folders from a crash.
func CleanupWorkDirs() {
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), WorkDirPrefix) {
			_ = os.RemoveAll(filepath.Join(os.TempDir(), e.Name()))
		}
	}
}

// Result is the outcome of one expanded run.
type Result struct {
	Exit     string
	Code     int
	Output   string
	Duration time.Duration
	Err      error
	WorkDir  string
}

// Execute runs one expanded invocation. workdir may be empty.
func (r Runner) Execute(ctx context.Context, run ExpandedRun, workdir string, sink io.Writer) Result {
	start := time.Now()
	var buf bytes.Buffer
	out := io.Writer(&buf)
	if sink != nil {
		out = io.MultiWriter(&buf, sink)
	}
	env := overlayEnv(run.Env)
	code := 0
	exit := "0"
	var runErr error
	for i, st := range run.Steps {
		if sink != nil && len(run.Steps) > 1 {
			_, _ = fmt.Fprintf(sink, "== step %d: %s\n", i+1, QuoteCmd(st.Command, st.Args))
		}
		c, err := r.runStep(ctx, run.Plugin, st, env, workdir, out)
		if err != nil && c == 0 {
			runErr = err
			exit = "failed"
			code = 1
			if ctx.Err() == context.Canceled {
				exit = "cancelled"
			}
			if ctx.Err() == context.DeadlineExceeded {
				exit = "timeout"
			}
			break
		}
		if c != 0 {
			code = c
			exit = fmt.Sprintf("%d", c)
			if len(run.Steps) > 1 {
				runErr = fmt.Errorf("step %d exited %d", i+1, c)
			} else {
				runErr = fmt.Errorf("exit %d", c)
			}
			if ctx.Err() == context.Canceled {
				exit = "cancelled"
				runErr = fmt.Errorf("cancelled")
			}
			if ctx.Err() == context.DeadlineExceeded {
				exit = "timeout"
				runErr = fmt.Errorf("timeout")
			}
			break
		}
	}
	return Result{Exit: exit, Code: code, Output: buf.String(), Duration: time.Since(start), Err: runErr, WorkDir: workdir}
}

func (r Runner) runStep(ctx context.Context, p Plugin, st ExpandedStep, env []string, workdir string, out io.Writer) (int, error) {
	path, err := r.lookPath(st.Command)
	if err != nil {
		return 1, err
	}
	cmd := exec.Command(path, st.Args...)
	cmd.Env = env
	if workdir != "" {
		cmd.Dir = workdir
	}
	if p.Background {
		cmd.Stdin = nil
		cmd.Stdout = out
		cmd.Stderr = out
		if runtime.GOOS != "windows" {
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		}
		if err := cmd.Start(); err != nil {
			return 1, err
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			return exitCode(err), err
		case <-ctx.Done():
			killProcess(cmd, false)
			select {
			case waitErr := <-done:
				_ = waitErr
			case <-time.After(5 * time.Second):
				killProcess(cmd, true)
				waitErr := <-done
				_ = waitErr
			}
			return 1, ctx.Err()
		}
	}

	run := func() {
		cmd.Stdin = r.Stdin
		if cmd.Stdin == nil {
			cmd.Stdin = os.Stdin
		}
		cmd.Stdout = r.Stdout
		if cmd.Stdout == nil {
			cmd.Stdout = os.Stdout
		}
		cmd.Stderr = r.Stderr
		if cmd.Stderr == nil {
			cmd.Stderr = os.Stderr
		}
		_ = cmd.Run()
	}
	if r.Suspend != nil {
		r.Suspend(run)
	} else {
		run()
	}
	if cmd.ProcessState == nil {
		return 1, fmt.Errorf("command did not start")
	}
	return cmd.ProcessState.ExitCode(), nil
}

func overlayEnv(extra map[string]string) []string {
	env := os.Environ()
	index := map[string]int{}
	for i, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		index[k] = i
	}
	for k, v := range extra {
		pair := k + "=" + v
		if i, ok := index[k]; ok {
			env[i] = pair
			continue
		}
		env = append(env, pair)
	}
	return env
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	return 1
}

func killProcess(cmd *exec.Cmd, force bool) {
	if cmd.Process == nil {
		return
	}
	if runtime.GOOS == "windows" || force {
		_ = cmd.Process.Kill()
		return
	}
	_ = cmd.Process.Signal(syscall.SIGINT)
}

// Manager tracks background runs and the queue.
type Manager struct {
	mu       sync.Mutex
	runs     []*LiveRun
	queue    []*LiveRun
	active   int
	nextID   int
	maxKeep  int
	maxBG    int
	onChange func()
}

// LiveRun is one recorded plugin run.
// Status, Exit, Duration, and Cancel are updated from the runner goroutine and
// read from the UI thread, so callers must use the locked accessors.
type LiveRun struct {
	mu sync.Mutex

	ID       int
	Name     string
	Plugin   Plugin
	Started  time.Time
	Rows     int
	Status   string
	Exit     string
	Duration time.Duration
	Output   *SafeBuf
	Cancel   context.CancelFunc
	Follow   bool
}

// LiveState is a snapshot of the fields that change while a run is active.
type LiveState struct {
	Status   string
	Exit     string
	Duration time.Duration
}

func (r *LiveRun) SetStatus(status string) {
	r.mu.Lock()
	r.Status = status
	r.mu.Unlock()
}

func (r *LiveRun) SetCancel(cancel context.CancelFunc) {
	r.mu.Lock()
	r.Cancel = cancel
	r.mu.Unlock()
}

func (r *LiveRun) Finish(status, exit string, duration time.Duration) {
	r.mu.Lock()
	r.Status = status
	r.Exit = exit
	r.Duration = duration
	r.mu.Unlock()
}

func (r *LiveRun) State() LiveState {
	r.mu.Lock()
	defer r.mu.Unlock()
	return LiveState{Status: r.Status, Exit: r.Exit, Duration: r.Duration}
}

func (r *LiveRun) CancelIfActive() {
	r.mu.Lock()
	cancel := r.Cancel
	status := r.Status
	r.mu.Unlock()
	if cancel != nil && (status == "running" || status == "queued") {
		cancel()
	}
}

// SafeBuf is a concurrency-safe output buffer.
type SafeBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *SafeBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *SafeBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func NewManager() *Manager {
	return &Manager{maxKeep: MaxKeptRuns, maxBG: MaxBackground}
}

func (m *Manager) SetOnChange(fn func()) { m.onChange = fn }

func (m *Manager) notify() {
	if m.onChange != nil {
		m.onChange()
	}
}

func (m *Manager) Snapshot() []*LiveRun {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*LiveRun, len(m.runs))
	copy(out, m.runs)
	return out
}

func (m *Manager) Get(id int) *LiveRun {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.runs {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (m *Manager) Enqueue(run *LiveRun, start func(*LiveRun)) {
	m.mu.Lock()
	m.nextID++
	run.ID = m.nextID
	run.Output = &SafeBuf{}
	run.Follow = true
	m.runs = append(m.runs, run)
	m.trimLocked()
	if m.active >= m.maxBG {
		run.SetStatus("queued")
		m.queue = append(m.queue, run)
		m.mu.Unlock()
		m.notify()
		return
	}
	m.active++
	run.SetStatus("running")
	m.mu.Unlock()
	m.notify()
	go m.launch(run, start)
}

func (m *Manager) launch(run *LiveRun, start func(*LiveRun)) {
	start(run)
	m.mu.Lock()
	m.active--
	var next *LiveRun
	if len(m.queue) > 0 {
		next = m.queue[0]
		m.queue = m.queue[1:]
		m.active++
		next.SetStatus("running")
	}
	m.trimLocked()
	m.mu.Unlock()
	m.notify()
	if next != nil {
		go m.launch(next, start)
	}
}

func (m *Manager) trimLocked() {
	if len(m.runs) <= m.maxKeep {
		return
	}
	keep := m.runs[len(m.runs)-m.maxKeep:]
	m.runs = keep
}

func (m *Manager) Active() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active
}

// ConfirmLines builds the expanded command lines shown in the confirm dialog.
func ConfirmLines(runs []ExpandedRun) []string {
	var lines []string
	for _, run := range runs {
		for _, st := range run.Steps {
			lines = append(lines, QuoteCmd(st.Command, st.Args))
		}
	}
	return lines
}

// CapConfirmLines keeps the first 20 lines and adds a remainder marker.
func CapConfirmLines(lines []string) []string {
	if len(lines) <= ConfirmLineLimit {
		return lines
	}
	out := append([]string{}, lines[:ConfirmLineLimit]...)
	out = append(out, fmt.Sprintf("+%d more lines", len(lines)-ConfirmLineLimit))
	return out
}
