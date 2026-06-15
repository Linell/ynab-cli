package output

import (
	"fmt"
	"strconv"
	"strings"
)

// Currency describes how to render a milliunit amount for display. Use
// DefaultCurrency.
type Currency struct {
	Symbol           string
	SymbolFirst      bool
	DecimalDigits    int
	GroupSeparator   string
	DecimalSeparator string
}

// DefaultCurrency is a US-dollar style format used when a budget's
// currency_format is unavailable.
var DefaultCurrency = Currency{
	Symbol:           "$",
	SymbolFirst:      true,
	DecimalDigits:    2,
	GroupSeparator:   ",",
	DecimalSeparator: ".",
}

// Format renders a milliunit amount per the currency's symbol, grouping, and
// decimal settings, e.g. -29962500 -> "-$29,962.50".
func (c Currency) Format(milliunits int64) string {
	neg := milliunits < 0
	if neg {
		milliunits = -milliunits
	}

	digits := max(c.DecimalDigits, 0)
	// Convert milliunits (3 fractional digits) to the display scale, rounding.
	var scaled int64
	if digits <= 3 {
		div := pow10(3 - digits)
		scaled = (milliunits + div/2) / div
	} else {
		scaled = milliunits * pow10(digits-3)
	}
	unit := pow10(digits)
	whole := scaled / unit
	frac := scaled % unit

	num := group(strconv.FormatInt(whole, 10), c.GroupSeparator)
	if digits > 0 {
		num += c.DecimalSeparator + leftPad(strconv.FormatInt(frac, 10), digits)
	}

	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	if c.SymbolFirst {
		b.WriteString(c.Symbol)
		b.WriteString(num)
	} else {
		b.WriteString(num)
		b.WriteString(c.Symbol)
	}
	return b.String()
}

// FormatMoney renders a milliunit amount (1000 = 1.00) as a US-dollar string,
// e.g. -29962500 -> "-$29,962.50".
func FormatMoney(milliunits int64) string {
	return DefaultCurrency.Format(milliunits)
}

func pow10(n int) int64 {
	p := int64(1)
	for ; n > 0; n-- {
		p *= 10
	}
	return p
}

func leftPad(s string, width int) string {
	for len(s) < width {
		s = "0" + s
	}
	return s
}

// group inserts sep every three digits from the right of a non-negative
// integer string.
func group(digits, sep string) string {
	if sep == "" || len(digits) <= 3 {
		return digits
	}
	var b strings.Builder
	first := len(digits) % 3
	if first == 0 {
		first = 3
	}
	b.WriteString(digits[:first])
	for i := first; i < len(digits); i += 3 {
		b.WriteString(sep)
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}

// ParseMoney converts a user-entered amount into milliunits. It accepts forms
// like "-25.00", "25", "-25", "1,234.56", and a trailing currency symbol. The
// sign is preserved; callers decide whether a sign is required (outflows are
// negative in YNAB).
func ParseMoney(s string) (int64, error) {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0, fmt.Errorf("empty amount")
	}
	// Strip common currency symbols and thousands separators.
	t = strings.NewReplacer("$", "", ",", "", "_", "").Replace(t)

	neg := false
	switch t[0] {
	case '-':
		neg = true
		t = t[1:]
	case '+':
		t = t[1:]
	}
	if t == "" {
		return 0, fmt.Errorf("invalid amount %q", s)
	}

	intPart, fracPart, hasFrac := strings.Cut(t, ".")
	if intPart == "" {
		intPart = "0"
	}
	whole, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	var frac int64
	if hasFrac {
		// Pad/truncate the fractional part to exactly 3 milliunit digits.
		if len(fracPart) > 3 {
			fracPart = fracPart[:3]
		}
		for len(fracPart) < 3 {
			fracPart += "0"
		}
		frac, err = strconv.ParseInt(fracPart, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid amount %q", s)
		}
	}
	milli := whole*1000 + frac
	if neg {
		milli = -milli
	}
	return milli, nil
}
