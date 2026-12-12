package insights

import (
	"math"
	"testing"
	"time"
)

func f(v float64) *float64 { return &v }

func TestPearsonAndWeekdays(t *testing.T) {
	r, ok := pearson([]float64{1, 2, 3, 4}, []float64{2, 4, 6, 8})
	if !ok || math.Abs(r-1) > 1e-9 {
		t.Errorf("perfect correlation: %v %v", r, ok)
	}
	if _, ok := pearson([]float64{1, 1, 1}, []float64{1, 2, 3}); ok {
		t.Error("zero variance must not correlate")
	}
	monday := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	w := weekdayMeans(monday, []*float64{f(2), nil, f(1), f(1), f(1), f(1), f(1), f(4)}) // Mon..Sun, Mon
	if *w[0] != 3 || w[1] != nil {
		t.Errorf("weekday means: Mon=%v Tue=%v", *w[0], w[1])
	}
}

func TestCorrelationsNeedEnoughSignal(t *testing.T) {
	var coding, tasks, flat []*float64
	for i := 0; i < 28; i++ {
		c := float64(i % 2) // coding every other day
		coding = append(coding, f(c*3))
		tasks = append(tasks, f(c*2+float64(i%3)*0.1))
		flat = append(flat, f(0))
	}
	got := correlations(map[string][]*float64{Coding: coding, Tasks: tasks, Notes: flat, Habits: nil, Spending: nil}, "INR")
	if len(got) != 1 || got[0].Pair != [2]string{Coding, Tasks} || got[0].Strength != "strong" || got[0].WithA <= got[0].WithoutA {
		t.Fatalf("correlations: %+v", got)
	}
	if want := "On days you code, you complete more tasks: 2.1 on average, vs 0.1 on other days"; got[0].Summary[:len(want)] != want {
		t.Errorf("summary: %q", got[0].Summary)
	}
	if humanNumber(8166.67) != "8,167" || humanNumber(1.25) != "1.2" && humanNumber(1.25) != "1.3" || humanNumber(2) != "2" {
		t.Errorf("humanNumber: %s %s %s", humanNumber(8166.67), humanNumber(1.25), humanNumber(2))
	}
}
