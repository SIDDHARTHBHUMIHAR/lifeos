package progress

import "testing"

func TestCurve(t *testing.T) {
	cases := []struct {
		xp    int64
		level int
		from  int64
		to    int64
	}{{0, 1, 0, 100}, {99, 1, 0, 100}, {100, 2, 100, 300}, {299, 2, 100, 300}, {300, 3, 300, 600}, {5500, 11, 5500, 6600}}
	for _, c := range cases {
		l := curve(c.xp, 100)
		if l.Level != c.level || l.From != c.from || l.To != c.to {
			t.Errorf("curve(%d) = %+v, want level %d [%d, %d)", c.xp, l, c.level, c.from, c.to)
		}
	}
}

func TestCompute(t *testing.T) {
	p := Compute(Counts{TasksDone: 12, HabitLogs: 20, LongestHabitStreak: 9, MaxSteps: 12000, GameBest: 1500, GameRuns: 4})
	// 120 operations + (100+90) discipline + 30+4 play = 344 XP → level 3.
	if p.Level.XP != 344 || p.Level.Level != 3 || p.Title != "Scout" {
		t.Fatalf("level: %+v %s", p.Level, p.Title)
	}
	unlocked := map[string]bool{}
	for _, a := range p.Achievements {
		unlocked[a.Key] = a.Unlocked
		if a.Value > a.Target {
			t.Errorf("%s value %v above target %v", a.Key, a.Value, a.Target)
		}
	}
	for _, k := range []string{"first-op", "week-streak", "ten-k", "road"} {
		if !unlocked[k] {
			t.Errorf("%s should be unlocked", k)
		}
	}
	for _, k := range []string{"centurion", "month-streak", "objective"} {
		if unlocked[k] {
			t.Errorf("%s should be locked", k)
		}
	}
	if len(p.Skills) != 8 || p.Skills[0].Level != 2 { // 120 XP on the skill curve (50): level 2
		t.Fatalf("skills: %+v", p.Skills[0])
	}
}
