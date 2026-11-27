package game

import "testing"

func TestRNGGoldenVectors(t *testing.T) {
	// Copy these into the TypeScript test: the JS port must print the same.
	r := NewRNG(42)
	got := []uint32{r.Next(), r.Next(), r.Next()}
	t.Logf("rng(42) first three: %v", got)
	r2 := NewRNG(42)
	for i, want := range got {
		if v := r2.Next(); v != want {
			t.Fatalf("not repeatable at %d", i)
		}
	}
	b := NewRNG(7)
	for i := 0; i < 100000; i++ {
		if v := b.Below(13); v < 0 || v >= 13 {
			t.Fatalf("Below out of range: %d", v)
		}
	}
	t.Logf("SeedFromText(banana)=%d ParseSeed(12345)=%d ParseSeed(banana)=%d",
		SeedFromText("banana"), ParseSeed("12345"), ParseSeed("banana"))
	if ParseSeed("12345") != 12345 || ParseSeed("banana") != SeedFromText("banana") {
		t.Fatal("ParseSeed wrong")
	}
}

func TestMazeDeterministicAndDistinct(t *testing.T) {
	a, b, c := GenerateMaze(42, 20, 14), GenerateMaze(42, 20, 14), GenerateMaze(43, 20, 14)
	if a.Hash() != b.Hash() {
		t.Fatal("same seed gave different mazes")
	}
	if a.Hash() == c.Hash() {
		t.Fatal("different seeds gave the same maze")
	}
	t.Logf("golden hash seed=42 20x14: %08x", a.Hash())
	t.Logf("golden hash seed=SeedFromText(banana) 20x14: %08x", GenerateMaze(SeedFromText("banana"), 20, 14).Hash())
}

func TestMazeFullyConnectedAndBordered(t *testing.T) {
	for s := uint32(0); s < 300; s++ {
		m := GenerateMaze(s, 5+int(s%30), 5+int(s*7%30))
		total, sx, sy := 0, -1, -1
		for y := 0; y < m.TilesH; y++ {
			for x := 0; x < m.TilesW; x++ {
				if !m.Solid(x, y) {
					total++
					if sx < 0 {
						sx, sy = x, y
					}
				}
			}
		}
		seen := map[[2]int]bool{{sx, sy}: true}
		q := [][2]int{{sx, sy}}
		for len(q) > 0 {
			p := q[0]
			q = q[1:]
			for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				n := [2]int{p[0] + d[0], p[1] + d[1]}
				if !m.Solid(n[0], n[1]) && !seen[n] {
					seen[n] = true
					q = append(q, n)
				}
			}
		}
		if len(seen) != total {
			t.Fatalf("seed %d: %d of %d open tiles reachable", s, len(seen), total)
		}
		for x := 0; x < m.TilesW; x++ {
			if !m.Solid(x, 0) || !m.Solid(x, m.TilesH-1) {
				t.Fatalf("seed %d: open border", s)
			}
		}
		for y := 0; y < m.TilesH; y++ {
			if !m.Solid(0, y) || !m.Solid(m.TilesW-1, y) {
				t.Fatalf("seed %d: open border", s)
			}
		}
	}
}

func TestMazeClampsDimensions(t *testing.T) {
	m := GenerateMaze(1, 0, 500)
	if m.CellsW != MinMazeDim || m.CellsH != MaxMazeDim {
		t.Fatalf("got %dx%d", m.CellsW, m.CellsH)
	}
}
