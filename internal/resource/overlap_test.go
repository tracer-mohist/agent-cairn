package resource

import "testing"

func TestOverlapsComponentContainment(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"shared/a", "shared/a/b", true},
		{"shared/a/b", "shared/a", true},
		{"shared/a", "shared/a", true},
		{"shared/ab", "shared/a", false}, // R5 sibling prefix trap
		{"shared/docs", "shared/docs/x.md", true},
		{"projects/foo", "shared/foo", false},
	}
	for _, c := range cases {
		if got := Overlaps(c.a, c.b); got != c.want {
			t.Fatalf("Overlaps(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestModesConflict(t *testing.T) {
	if ModesConflict(ModeRead, ModeRead) {
		t.Fatal("read+read should not conflict")
	}
	if !ModesConflict(ModeRead, ModeExclusive) {
		t.Fatal("read+exclusive should conflict")
	}
	if !ModesConflict(ModeExclusive, ModeExclusive) {
		t.Fatal("exclusive+exclusive should conflict")
	}
}
