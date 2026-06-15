package output

import "testing"

func TestParseMoney(t *testing.T) {
	cases := map[string]int64{
		"-25.00":   -25000,
		"25":       25000,
		"-25":      -25000,
		"+25":      25000,
		"1,234.56": 1234560,
		"$50.00":   50000,
		"0.001":    1,
		"-0.5":     -500,
		".50":      500,
		"10.9999":  10999, // truncates beyond milliunits
	}
	for in, want := range cases {
		got, err := ParseMoney(in)
		if err != nil {
			t.Errorf("ParseMoney(%q) error: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("ParseMoney(%q) = %d, want %d", in, got, want)
		}
	}
	for _, bad := range []string{"", "abc", "-", "1.2.3"} {
		if _, err := ParseMoney(bad); err == nil {
			t.Errorf("ParseMoney(%q) expected error, got nil", bad)
		}
	}
}

func TestCurrencyFormatDefault(t *testing.T) {
	cases := map[int64]string{
		0:          "$0.00",
		1000:       "$1.00",
		-25000:     "-$25.00",
		-29962500:  "-$29,962.50",
		1234567000: "$1,234,567.00",
		999:        "$1.00", // rounds to nearest cent
		100000:     "$100.00",
	}
	for in, want := range cases {
		if got := DefaultCurrency.Format(in); got != want {
			t.Errorf("DefaultCurrency.Format(%d) = %q, want %q", in, got, want)
		}
	}
}
