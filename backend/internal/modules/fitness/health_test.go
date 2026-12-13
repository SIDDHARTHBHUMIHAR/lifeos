package fitness

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestNumber(t *testing.T) {
	cases := []struct {
		key, in string
		want    float64
		empty   bool
		bad     bool
	}{
		{"steps", `8123`, 8123, false, false},
		{"steps", `"8,123"`, 8123, false, false},
		{"steps", `"8 123 steps"`, 8123, false, false},
		{"steps", `"8.123"`, 8123, false, false}, // a thousands dot, not a decimal
		{"distance_km", `"5.2 km"`, 5.2, false, false},
		{"distance_km", `"5,2 km"`, 5.2, false, false}, // decimal comma
		{"distance_km", `"3.1 mi"`, 4.989, false, false},
		{"distance_km", `"850 m"`, 0.85, false, false},
		{"weight_kg", `"154 lb"`, 69.85, false, false},
		{"active_kcal", `"2092 kJ"`, 500, false, false},
		{"sleep_hours", `"450 min"`, 7.5, false, false},
		{"exercise_min", `"34 min"`, 34, false, false},
		{"steps", `""`, 0, true, false},
		{"steps", `null`, 0, true, false},
		{"steps", `"lots"`, 0, false, true},
		{"steps", `true`, 0, false, true},
	}
	for _, c := range cases {
		got, err := number(json.RawMessage(c.in), c.key)
		switch {
		case c.empty:
			if err != errEmpty {
				t.Errorf("%s %s: want empty, got %v %v", c.key, c.in, got, err)
			}
		case c.bad:
			if err == nil {
				t.Errorf("%s %s: want an error, got %v", c.key, c.in, got)
			}
		case err != nil || math.Abs(got-c.want) > 0.01:
			t.Errorf("%s %s = %v %v, want %v", c.key, c.in, got, err, c.want)
		}
	}
}

func TestParseDay(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	now := time.Date(2026, 12, 13, 20, 0, 0, 0, time.UTC) // 01:30 on the 14th in India
	for in, want := range map[string]string{
		"": "2026-12-14", "today": "2026-12-14", "Yesterday": "2026-12-13", "2026-12-01": "2026-12-01",
		"2026-12-10T23:30:00+05:30": "2026-12-10",
	} {
		d, err := parseDay(in, ist, now)
		if err != nil || d.Format(time.DateOnly) != want {
			t.Errorf("parseDay(%q) = %v %v, want %s", in, d, err, want)
		}
	}
	if _, err := parseDay("14 Dec 2026 at 9:00 PM", ist, now); err == nil {
		t.Error("a formatted date should be refused with a helpful error")
	}
}
