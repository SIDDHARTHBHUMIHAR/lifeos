package finance

import "testing"

func TestParseAmount(t *testing.T) {
	cases := map[string]int64{
		"1,234.50": 123450, "₹ 1,234.5": 123450, "-99": -9900, "(99.00)": -9900, "1,234.50 Dr": -123450,
		"1,234.50 Cr": 123450, "0.999": 99, ".5": 50, "+12": 1200, "Rs. 45": 4500,
	}
	for in, want := range cases {
		if got, err := parseAmount(in, 2); err != nil || got != want {
			t.Errorf("parseAmount(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	if got, _ := parseAmount("1,500", 0); got != 1500 {
		t.Errorf("zero-decimal currency: %d", got)
	}
	for _, bad := range []string{"", "abc", "1.2.3", "--"} {
		if _, err := parseAmount(bad, 2); err == nil {
			t.Errorf("parseAmount(%q) should fail", bad)
		}
	}
}

func TestDetectDelimiter(t *testing.T) {
	for text, want := range map[string]rune{"a,b,c\n1,2,3": ',', "a;b;c\n1;2;3": ';', "a\tb\tc": '\t', "a|b": '|'} {
		if got := detectDelimiter(text); got != want {
			t.Errorf("detectDelimiter(%q) = %q", text, got)
		}
	}
}
