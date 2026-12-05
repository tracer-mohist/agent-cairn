package schema

import "testing"

func TestValidateID(t *testing.T) {
	ok := []string{"T-001", "agent", "a", "A1._-x"}
	for _, id := range ok {
		if err := ValidateID(id); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	bad := []string{"", "-x", "con", "COM1", "has space", string(make([]byte, 70))}
	for _, id := range bad {
		if err := ValidateID(id); err == nil {
			t.Fatalf("expected error for %q", id)
		}
	}
}
