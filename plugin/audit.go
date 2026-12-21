package plugin

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var (
	flagNames = map[string]bool{
		"--password": true, "--passwd": true, "--token": true, "--access-token": true,
		"--api-key": true, "--secret": true, "--client-secret": true, "--sas-token": true,
	}
	nameSecret = regexp.MustCompile(`(?i)(TOKEN|PASSWORD|PASSWD|SECRET|KEY)`)
	jwtRE      = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)
	refTokenRE = regexp.MustCompile(`cmVmdGtu[A-Za-z0-9+/=_-]*`)
	sigRE      = regexp.MustCompile(`sig=[^&\s]+`)
)

func bareArg(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		switch r {
		case '@', '%', '+', '=', ':', ',', '.', '/', '_', '-':
			continue
		default:
			return false
		}
	}
	return true
}

// QuoteArg renders one argument POSIX-shell style.
func QuoteArg(s string) string {
	if s == "" {
		return "''"
	}
	if bareArg(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Redact replaces secret material in one argument or env value.
func Redact(s string) string {
	s = jwtRE.ReplaceAllString(s, "***")
	s = refTokenRE.ReplaceAllString(s, "***")
	s = sigRE.ReplaceAllString(s, "sig=***")
	if i := strings.IndexByte(s, '='); i > 0 {
		name := s[:i]
		if !strings.HasPrefix(name, "-") && nameSecret.MatchString(name) {
			return name + "=***"
		}
	}
	return s
}

// RedactArgs redacts each argument, including --flag value pairs.
func RedactArgs(args []string) []string {
	out := make([]string, len(args))
	skip := false
	for i, a := range args {
		if skip {
			out[i] = "***"
			skip = false
			continue
		}
		if flag, _, ok := strings.Cut(a, "="); ok && flagNames[flag] {
			out[i] = flag + "=***"
			continue
		}
		if flagNames[a] {
			out[i] = a
			skip = true
			continue
		}
		out[i] = Redact(a)
	}
	return out
}

// QuoteCmd joins a command and its arguments after redaction.
func QuoteCmd(command string, args []string) string {
	parts := []string{QuoteArg(command)}
	redacted := RedactArgs(args)
	for _, a := range redacted {
		parts = append(parts, QuoteArg(a))
	}
	return strings.Join(parts, " ")
}

// QuoteSteps joins steps with && after redaction.
func QuoteSteps(steps []ExpandedStep) string {
	parts := make([]string, 0, len(steps))
	for _, st := range steps {
		parts = append(parts, QuoteCmd(st.Command, st.Args))
	}
	return strings.Join(parts, " && ")
}

// FormatAudit renders one plugin audit line.
func FormatAudit(e AuditEntry) string {
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	dur := formatDuration(e.Duration)
	return fmt.Sprintf("ts=%s kind=plugin tool=%s context=%s plugin=%s view=%s ro=%t rows=%d cmd=%s exit=%s duration=%s",
		e.Time.UTC().Format(time.RFC3339), e.Tool, e.Context, e.Plugin, e.View, e.ReadOnly, e.Rows, strconv.Quote(e.Cmd), e.Exit, dur)
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	sec := d.Seconds()
	if sec < 10 {
		return fmt.Sprintf("%.1fs", sec)
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", sec)
	}
	return d.Round(time.Millisecond).String()
}
