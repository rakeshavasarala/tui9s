package plugin

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestQuoteArg(t *testing.T) {
	require.Equal(t, "jf", QuoteArg("jf"))
	require.Equal(t, "build-scan", QuoteArg("build-scan"))
	require.Equal(t, "'a b'", QuoteArg("a b"))
	require.Equal(t, `'a'\''b'`, QuoteArg("a'b"))
	require.Equal(t, "''", QuoteArg(""))
}

func TestRedactRules(t *testing.T) {
	require.Equal(t, []string{"--password", "***"}, RedactArgs([]string{"--password", "s3cret"}))
	require.Equal(t, []string{"--token=***"}, RedactArgs([]string{"--token=abc"}))
	require.Equal(t, "MY_TOKEN=***", Redact("MY_TOKEN=abc"))
	require.Equal(t, "***", Redact("eyJhbGciOiJIUzI1NiJ9.aaa.bbb"))
	require.Equal(t, "***", Redact("cmVmdGtuOjAxOjxxxxxxxx"))
	require.Equal(t, "https://x/?sig=***", Redact("https://x/?sig=abcd"))
}

func TestFormatAudit(t *testing.T) {
	line := FormatAudit(AuditEntry{
		Time: time.Date(2026, 12, 21, 9, 41, 7, 0, time.UTC),
		Tool: "jf9s", Context: "acme-prod", Plugin: "xray-build-scan", View: "buildruns",
		ReadOnly: true, Rows: 1, Cmd: `jf build-scan web-app 418 --vuln`, Exit: "0", Duration: 14200 * time.Millisecond,
	})
	require.Equal(t, `ts=2026-12-21T09:41:07Z kind=plugin tool=jf9s context=acme-prod plugin=xray-build-scan view=buildruns ro=true rows=1 cmd="jf build-scan web-app 418 --vuln" exit=0 duration=14.2s`, line)

	cancel := FormatAudit(AuditEntry{Time: time.Date(2026, 12, 21, 9, 41, 7, 0, time.UTC), Tool: "jf9s", Exit: "cancelled", Duration: time.Second})
	require.Contains(t, cancel, "exit=cancelled")
	to := FormatAudit(AuditEntry{Time: time.Date(2026, 12, 21, 9, 41, 7, 0, time.UTC), Tool: "jf9s", Exit: "timeout", Duration: time.Second})
	require.Contains(t, to, "exit=timeout")
}

func TestQuoteSteps(t *testing.T) {
	cmd := QuoteSteps([]ExpandedStep{
		{Command: "echo", Args: []string{"a b"}},
		{Command: "echo", Args: []string{""}},
	})
	require.Equal(t, "echo 'a b' && echo ''", cmd)
}
