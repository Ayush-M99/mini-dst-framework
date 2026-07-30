package sim

import "testing"

func TestRNG_SameSeedSameSequence(t *testing.T) {
	a := NewRNG(0xC0FFEE)
	b := NewRNG(0xC0FFEE)

	for i := 0; i < 100; i++ {
		va, vb := a.Next(), b.Next()
		if va != vb {
			t.Fatalf("draw %d diverged: %d vs %d", i, va, vb)
		}
	}
}

func TestRNG_DifferentSeedsDiverge(t *testing.T) {
	a := NewRNG(1)
	b := NewRNG(2)

	same := true
	for i := 0; i < 20; i++ {
		if a.Next() != b.Next() {
			same = false
			break
		}
	}
	if same {
		t.Fatalf("expected different seeds to diverge within 20 draws")
	}
}

func TestRNG_SplitIsDeterministic(t *testing.T) {
	parent1 := NewRNG(42)
	parent2 := NewRNG(42)

	child1 := parent1.Split()
	child2 := parent2.Split()

	for i := 0; i < 20; i++ {
		if child1.Next() != child2.Next() {
			t.Fatalf("splitting identically-seeded parents at the same point should yield identical child streams")
		}
	}
}

func TestRNG_SplitDivergesFromParent(t *testing.T) {
	parent := NewRNG(42)
	child := parent.Split()

	same := true
	for i := 0; i < 20; i++ {
		if parent.Next() != child.Next() {
			same = false
			break
		}
	}
	if same {
		t.Fatalf("child stream should not match the parent's own continued stream")
	}
}

func TestRNG_IntnBounds(t *testing.T) {
	r := NewRNG(7)
	for i := 0; i < 1000; i++ {
		v := r.Intn(10)
		if v < 0 || v >= 10 {
			t.Fatalf("Intn(10) out of range: %d", v)
		}
	}
	if r.Intn(0) != 0 {
		t.Fatalf("Intn(0) should return 0")
	}
}
