package semantic

import (
	"strings"
	"testing"
)

func TestChunk(t *testing.T) {
	if chunk("   ") != nil {
		t.Fatal("empty text should give no chunks")
	}
	if c := chunk("short  note\n text"); len(c) != 1 || c[0] != "short note text" {
		t.Fatalf("short: %q", c)
	}
	long := strings.Repeat("word ", 1000) // 5000 chars
	c := chunk(long)
	if len(c) < 6 {
		t.Fatalf("long text: %d chunks", len(c))
	}
	for _, p := range c {
		if len([]rune(p)) > chunkChars || strings.HasPrefix(p, "ord") {
			t.Fatalf("chunk cut mid-word or too long: %q", p[:20])
		}
	}
	if c := chunk(strings.Repeat("x", chunkChars*maxChunks*2)); len(c) != maxChunks {
		t.Fatalf("cap: %d", len(c))
	}
}

func TestVector(t *testing.T) {
	v := Vector{0.5, -1, 2.25e-3}
	raw, _ := v.Value()
	var back Vector
	if err := back.Scan([]byte(raw.(string))); err != nil || len(back) != 3 || back[1] != -1 || back[2] != 2.25e-3 {
		t.Fatalf("round trip %v: %v %v", raw, back, err)
	}
}
