package ui

// HeaderInfo supplies product-specific header fields.
type HeaderInfo interface {
	HeaderText(readOnly bool) string
}

type StaticHeader struct {
	Text string
}

func (s StaticHeader) HeaderText(readOnly bool) string {
	if readOnly {
		return s.Text + " [red]RO[-]"
	}
	return s.Text
}
