// Package output renders command results either as human-readable tables or as
// JSON, and provides milliunit money formatting/parsing helpers.
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// Format selects how results are rendered.
type Format string

const (
	FormatTable Format = "table"
	FormatJSON  Format = "json"
)

// ParseFormat validates a user-supplied format string.
func ParseFormat(s string) (Format, error) {
	switch Format(s) {
	case FormatTable, FormatJSON:
		return Format(s), nil
	case "":
		return FormatTable, nil
	default:
		return "", fmt.Errorf("invalid output format %q (want table or json)", s)
	}
}

// Align controls per-column justification in Table output.
type Align int

const (
	AlignLeft Align = iota
	AlignRight
)

// Renderer writes results in the configured format to a writer.
type Renderer struct {
	W      io.Writer
	Format Format
}

// JSON writes v as indented JSON. Used both for explicit --output json and as
// the natural representation of single-object detail commands.
func (r *Renderer) JSON(v any) error {
	enc := json.NewEncoder(r.W)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// Table writes a header and rows in aligned columns. aligns gives the
// justification per column (defaulting to left for any column not specified);
// numeric/money columns should be AlignRight so decimal points line up. Columns
// are sized to their widest cell with a two-space gutter, and no trailing
// whitespace is emitted.
func (r *Renderer) Table(headers []string, rows [][]string, aligns ...Align) error {
	n := len(headers)
	width := make([]int, n)
	for i, h := range headers {
		width[i] = cellWidth(h)
	}
	for _, row := range rows {
		for i := 0; i < n && i < len(row); i++ {
			if w := cellWidth(row[i]); w > width[i] {
				width[i] = w
			}
		}
	}
	alignOf := func(i int) Align {
		if i < len(aligns) {
			return aligns[i]
		}
		return AlignLeft
	}

	formatRow := func(cells []string) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			cell := ""
			if i < len(cells) {
				cell = cells[i]
			}
			pad := width[i] - cellWidth(cell)
			if pad < 0 {
				pad = 0
			}
			last := i == n-1
			switch {
			case alignOf(i) == AlignRight:
				b.WriteString(strings.Repeat(" ", pad))
				b.WriteString(cell)
			case last:
				b.WriteString(cell) // no trailing pad on the final column
			default:
				b.WriteString(cell)
				b.WriteString(strings.Repeat(" ", pad))
			}
			if !last {
				b.WriteString("  ")
			}
		}
		// A right-aligned final column shorter than its header leaves trailing
		// spaces; trim them so output stays clean.
		return strings.TrimRight(b.String(), " ")
	}

	var out strings.Builder
	out.WriteString(formatRow(headers))
	out.WriteByte('\n')
	for _, row := range rows {
		out.WriteString(formatRow(row))
		out.WriteByte('\n')
	}
	_, err := io.WriteString(r.W, out.String())
	return err
}

// cellWidth reports a cell's display width in columns. It counts runes rather
// than bytes so multi-byte characters (e.g. a non-breaking space in an account
// name) don't throw off alignment. East-Asian wide characters are not special
// cased.
func cellWidth(s string) int {
	return utf8.RuneCountInString(s)
}
