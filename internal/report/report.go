// Package report writes analysis results as aligned text tables, JSON or
// Markdown.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

// Format is an output format.
type Format string

// Output formats.
const (
	Table    Format = "table"
	JSON     Format = "json"
	Markdown Format = "markdown"
)

// ParseFormat reads a format name; "md" is accepted for markdown.
func ParseFormat(s string) (Format, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "table", "text":
		return Table, nil
	case "json":
		return JSON, nil
	case "markdown", "md":
		return Markdown, nil
	}
	return "", fmt.Errorf("unknown format %q (want table, json or markdown)", s)
}

// grid is a titled table rendered in any of the formats.
type grid struct {
	title  string
	header []string
	rows   [][]string
	right  map[int]bool // right-aligned columns in Markdown
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func (g grid) table(w io.Writer) error {
	if g.title != "" {
		if _, err := fmt.Fprintf(w, "%s\n", g.title); err != nil {
			return err
		}
	}
	if len(g.rows) == 0 {
		_, err := fmt.Fprintln(w, "  (none)")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "  "+strings.Join(g.header, "\t"))
	for _, r := range g.rows {
		_, _ = fmt.Fprintln(tw, "  "+strings.Join(r, "\t"))
	}
	return tw.Flush()
}

func (g grid) markdown(w io.Writer) error {
	if g.title != "" {
		if _, err := fmt.Fprintf(w, "### %s\n\n", g.title); err != nil {
			return err
		}
	}
	if len(g.rows) == 0 {
		_, err := fmt.Fprintln(w, "_None._")
		return err
	}
	var b strings.Builder
	b.WriteString("| " + strings.Join(escapeAll(g.header), " | ") + " |\n|")
	for i := range g.header {
		if g.right[i] {
			b.WriteString("---:|")
		} else {
			b.WriteString("---|")
		}
	}
	b.WriteString("\n")
	for _, r := range g.rows {
		b.WriteString("| " + strings.Join(escapeAll(r), " | ") + " |\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func escapeAll(cells []string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = mdEscape(c)
	}
	return out
}

// mdEscape keeps a cell inside its Markdown table column.
func mdEscape(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// pct formats a 0..1 fraction as a whole percentage.
func pct(f float64) string { return fmt.Sprintf("%.0f%%", f*100) }

// bar draws a ten-cell meter for a 0..1 value.
func bar(f float64) string {
	n := int(f*10 + 0.5)
	n = max(0, min(10, n))
	return strings.Repeat("#", n) + strings.Repeat(".", 10-n)
}
