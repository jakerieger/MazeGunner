package game

const (
	TileSize   = 32.0
	MinMazeDim = 5
	MaxMazeDim = 64

	// Fraction of interior walls removed after carving, in permille, so the
	// maze has loops (a perfect maze is a poor shooter arena). Integer math
	// on purpose: no float rounding differences between Go and JS.
	loopPermille = 120
)

// Maze is a CellsW x CellsH logical maze expanded into a (2W+1) x (2H+1) grid
// of tiles that are each wall or open. Rendering and collision both use this.
type Maze struct {
	CellsW, CellsH int
	TilesW, TilesH int
	Tiles          []uint8
}

// Reports whether a tile is a wall. Out of bounds counts as solid.
func (m *Maze) Solid(tx, ty int) bool {
	if tx < 0 || ty < 0 || tx >= m.TilesW || ty >= m.TilesH {
		return true
	}
	return m.Tiles[ty*m.TilesW+tx] != 0
}

// Is the world-space center of logical cell (cx, cy).
func (m *Maze) CellCenter(cx, cy int) (x, y float64) {
	return (float64(2*cx) + 1.5) * TileSize, (float64(2*cy) + 1.5) * TileSize
}

// Is FNV-1a over dimensions + tiles. The server sends it so clients can
// verify that the maze they generated from the seed is identical.
func (m *Maze) Hash() uint32 {
	h := uint32(2166136261)
	mix := func(b uint8) { h ^= uint32(b); h *= 16777619 }
	mix(uint8(m.CellsW))
	mix(uint8(m.CellsH))
	for _, t := range m.Tiles {
		mix(t)
	}
	return h
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Deterministic: the same (seed, w, h) yields the identical
// maze on every platform, and must stay identical to the TypeScript port.
// The ORDER of every RNG call below is part of the contract.
func GenerateMaze(seed uint32, cellsW, cellsH int) *Maze {
	cw := clamp(cellsW, MinMazeDim, MaxMazeDim)
	ch := clamp(cellsH, MinMazeDim, MaxMazeDim)

	m := &Maze{CellsW: cw, CellsH: ch, TilesW: 2*cw + 1, TilesH: 2*ch + 1}
	m.Tiles = make([]uint8, m.TilesW*m.TilesH)
	for i := range m.Tiles {
		m.Tiles[i] = 1
	}
	open := func(tx, ty int) { m.Tiles[ty*m.TilesW+tx] = 0 }

	rng := NewRNG(seed)
	visited := make([]bool, cw*ch)

	// Iterative randomized DFS (recursive backtracker).
	sx := rng.Below(cw)
	sy := rng.Below(ch)
	visited[sy*cw+sx] = true
	open(2*sx+1, 2*sy+1)
	type cell struct{ x, y int }
	stack := []cell{{sx, sy}}

	dx := [4]int{0, 1, 0, -1} // N, E, S, W
	dy := [4]int{-1, 0, 1, 0}

	for len(stack) > 0 {
		c := stack[len(stack)-1]
		var cand [4]int
		n := 0
		for d := 0; d < 4; d++ {
			nx, ny := c.x+dx[d], c.y+dy[d]
			if nx >= 0 && ny >= 0 && nx < cw && ny < ch && !visited[ny*cw+nx] {
				cand[n] = d
				n++
			}
		}
		if n == 0 {
			stack = stack[:len(stack)-1]
			continue
		}
		d := cand[rng.Below(n)]
		nx, ny := c.x+dx[d], c.y+dy[d]
		visited[ny*cw+nx] = true
		open(2*c.x+1+dx[d], 2*c.y+1+dy[d]) // knock out the wall between
		open(2*nx+1, 2*ny+1)
		stack = append(stack, cell{nx, ny})
	}

	// Braiding: collect interior walls that sit between two cells (scan order
	// is row-major, part of the contract), shuffle, then open a fraction.
	var walls []cell
	for ty := 1; ty < m.TilesH-1; ty++ {
		for tx := 1; tx < m.TilesW-1; tx++ {
			between := (tx%2 == 0 && ty%2 == 1) || (tx%2 == 1 && ty%2 == 0)
			if between && m.Solid(tx, ty) {
				walls = append(walls, cell{tx, ty})
			}
		}
	}
	for i := len(walls) - 1; i > 0; i-- { // Fisher-Yates
		j := rng.Below(i + 1)
		walls[i], walls[j] = walls[j], walls[i]
	}
	remove := len(walls) * loopPermille / 1000
	for i := 0; i < remove; i++ {
		open(walls[i].x, walls[i].y)
	}
	return m
}
