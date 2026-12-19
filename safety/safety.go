package safety

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rakeshavasarala/tui9s/resource"
)

type Gate struct {
	ReadOnly bool
}

func (g Gate) Check(mutates bool, summary string) error {
	if mutates && g.ReadOnly {
		if summary == "" {
			summary = "write"
		}
		return fmt.Errorf("read-only mode: %s blocked", summary)
	}
	return nil
}

func (g Gate) AllowWrite(method string) error {
	if g.ReadOnly {
		return fmt.Errorf("read-only mode: write blocked")
	}
	if method == "" || method == "GET" {
		return fmt.Errorf("mutate requires a write method")
	}
	return nil
}

func FilterActions(actions []resource.Action, caps resource.Capabilities) []resource.Action {
	return resource.FilterActions(actions, caps)
}

func NeedsTypedConfirm(level resource.ConfirmLevel, targets int) bool {
	return level == resource.ConfirmType || targets > 1
}

type AuditEntry struct {
	Time    time.Time
	Context string
	User    string
	Method  string
	Path    string
	Status  int
	Summary string
}

func AppendAudit(path string, e AuditEntry) error {
	if path == "" {
		return fmt.Errorf("audit path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	_, err = fmt.Fprintf(f, "%s context=%s user=%s method=%s path=%s status=%d summary=%s\n",
		e.Time.Format(time.RFC3339), e.Context, e.User, e.Method, e.Path, e.Status, e.Summary)
	return err
}
