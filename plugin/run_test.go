package plugin

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func buildHelper(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	name := "helper"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	out := filepath.Join(dir, name)
	cmd := exec.Command("go", "build", "-o", out, "./testdata/helper")
	cmd.Dir = "."
	b, err := cmd.CombinedOutput()
	require.NoError(t, err, string(b))
	return out
}

func TestBackgroundRunPrintsArgs(t *testing.T) {
	helper := buildHelper(t)
	r := Runner{LookPath: func(string) (string, error) { return helper, nil }}
	res := r.Execute(context.Background(), ExpandedRun{
		Plugin: Plugin{Background: true, Timeout: time.Second},
		Steps:  []ExpandedStep{{Command: "helper", Args: []string{"a b", "x;y"}}},
	}, "", nil)
	require.Equal(t, "0", res.Exit)
	require.Contains(t, res.Output, "args:a b|x;y")
}

func TestStepFailureAndWorkDirRemoval(t *testing.T) {
	helper := buildHelper(t)
	wd, err := PrepareWorkDir()
	require.NoError(t, err)
	r := Runner{LookPath: func(string) (string, error) { return helper, nil }}
	res := r.Execute(context.Background(), ExpandedRun{
		Plugin: Plugin{Background: true, WorkDir: true},
		Steps: []ExpandedStep{
			{Command: "helper", Args: []string{"--write", filepath.Join(wd, "one")}},
			{Command: "helper", Args: []string{"--exit", "7"}},
		},
	}, wd, nil)
	require.Equal(t, "7", res.Exit)
	require.Error(t, res.Err)
	require.Contains(t, res.Err.Error(), "step 2")
	require.NoError(t, os.RemoveAll(wd))
	_, err = os.Stat(wd)
	require.True(t, os.IsNotExist(err))
}

func TestTimeoutAndCancel(t *testing.T) {
	helper := buildHelper(t)
	r := Runner{LookPath: func(string) (string, error) { return helper, nil }}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	res := r.Execute(ctx, ExpandedRun{
		Plugin: Plugin{Background: true},
		Steps:  []ExpandedStep{{Command: "helper", Args: []string{"--sleep", "2000"}}},
	}, "", nil)
	require.Equal(t, "timeout", res.Exit)

	ctx, cancel = context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	res = r.Execute(ctx, ExpandedRun{
		Plugin: Plugin{Background: true},
		Steps:  []ExpandedStep{{Command: "helper", Args: []string{"--sleep", "2000"}}},
	}, "", nil)
	require.Equal(t, "cancelled", res.Exit)
}

func TestForegroundSuspend(t *testing.T) {
	helper := buildHelper(t)
	suspended := false
	r := Runner{
		LookPath: func(string) (string, error) { return helper, nil },
		Suspend: func(fn func()) {
			suspended = true
			fn()
		},
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}
	res := r.Execute(context.Background(), ExpandedRun{
		Plugin: Plugin{Background: false},
		Steps:  []ExpandedStep{{Command: "helper", Args: []string{"fg"}}},
	}, "", nil)
	require.True(t, suspended)
	require.Equal(t, "0", res.Exit)
}

func TestMissingCommand(t *testing.T) {
	r := Runner{LookPath: func(name string) (string, error) { return "", os.ErrNotExist }}
	err := r.CheckCommands(Plugin{ShortCut: "alt-x", Command: "jf"})
	require.EqualError(t, err, "Alt-x needs the jf CLI on PATH")
}

func TestQueueLimit(t *testing.T) {
	m := NewManager()
	started := make(chan struct{}, 8)
	release := make(chan struct{})
	for i := 0; i < 6; i++ {
		run := &LiveRun{Name: "p"}
		m.Enqueue(run, func(r *LiveRun) {
			started <- struct{}{}
			<-release
			r.Finish("ok", "0", time.Millisecond)
		})
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && m.Active() < 4 {
		time.Sleep(10 * time.Millisecond)
	}
	require.Equal(t, 4, m.Active())
	queued := 0
	for _, r := range m.Snapshot() {
		if r.State().Status == "queued" {
			queued++
		}
	}
	require.Equal(t, 2, queued)
	close(release)
}

func TestConfirmCap(t *testing.T) {
	var lines []string
	for i := 0; i < 23; i++ {
		lines = append(lines, "echo")
	}
	got := CapConfirmLines(lines)
	require.Len(t, got, 21)
	require.Equal(t, "+3 more lines", got[20])
}

func TestCleanupWorkDirs(t *testing.T) {
	dir, err := os.MkdirTemp("", WorkDirPrefix)
	require.NoError(t, err)
	CleanupWorkDirs()
	_, err = os.Stat(dir)
	require.True(t, os.IsNotExist(err))
}

func TestLiveRunStateConcurrent(t *testing.T) {
	run := &LiveRun{Name: "p", Output: &SafeBuf{}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 2000; i++ {
			run.SetCancel(func() {})
			run.Finish("ok", "0", time.Millisecond)
			run.SetStatus("running")
		}
	}()
	for i := 0; i < 2000; i++ {
		_ = run.State()
		run.CancelIfActive()
		_ = run.Output.String()
	}
	<-done
}
