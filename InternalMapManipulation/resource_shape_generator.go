package internalmapmanipulation

import (
	"container/heap"
	"fmt"
	"math/rand"

	domain "settlers2-final-go/DomainModel"
)

type hexQueueItem struct {
	h      Hex
	radius int
	tie    int
}
type hexQueue []hexQueueItem

func (q hexQueue) Len() int { return len(q) }
func (q hexQueue) Less(i, j int) bool {
	if q[i].radius != q[j].radius {
		return q[i].radius < q[j].radius
	}
	if q[i].tie != q[j].tie {
		return q[i].tie < q[j].tie
	}
	if q[i].h.R != q[j].h.R {
		return q[i].h.R < q[j].h.R
	}
	return q[i].h.Q < q[j].h.Q
}
func (q hexQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *hexQueue) Push(v any)   { *q = append(*q, v.(hexQueueItem)) }
func (q *hexQueue) Pop() any     { n := len(*q); v := (*q)[n-1]; *q = (*q)[:n-1]; return v }

// Shape is the legacy odd-square [][]bool mask kept for API/test compatibility.
// Internal map generation uses native domain.HexMask directly.
type Shape = [][]bool

// GenerateHexMask builds a compact, 6-neighbour-connected hexagonal footprint
// centred at (0,0). Offsets are stored in connected outward order so any prefix
// Offsets[:k] is also connected.
func GenerateHexMask(tiles int, seed int64) (HexMask, error) {
	if tiles < 1 {
		return HexMask{}, fmt.Errorf("shape requires at least one tile")
	}
	radius := 0
	for 1+3*radius*(radius+1) < tiles {
		radius++
	}
	if radius > 1024 {
		return HexMask{}, fmt.Errorf("shape too large")
	}
	rng := rand.New(rand.NewSource(seed))
	seen := make(map[Hex]bool, tiles*2)
	q := &hexQueue{}
	heap.Init(q)
	enqueue := func(h Hex) {
		if seen[h] || domain.HexDist(h, Hex{}) > radius {
			return
		}
		seen[h] = true
		heap.Push(q, hexQueueItem{h: h, radius: domain.HexDist(h, Hex{}), tie: rng.Intn(1 << 24)})
	}
	enqueue(Hex{})
	offsets := make([]Hex, 0, tiles)
	for placed := 0; placed < tiles; placed++ {
		if q.Len() == 0 {
			return HexMask{}, fmt.Errorf("cannot produce %d tiles", tiles)
		}
		item := heap.Pop(q).(hexQueueItem)
		offsets = append(offsets, item.h)
		for _, d := range domain.HexDirs {
			enqueue(item.h.Add(d))
		}
	}
	return HexMask{Offsets: offsets}, nil
}

// ExpandHexMask grows a HexMask by exact hexagonal neighbour rings.
func ExpandHexMask(mask HexMask, steps int) (HexMask, error) {
	if mask.Len() == 0 {
		return HexMask{}, fmt.Errorf("cannot expand empty hex mask")
	}
	if steps < 0 || steps > 16 {
		return HexMask{}, fmt.Errorf("invalid expansion %d", steps)
	}
	out := make([]Hex, len(mask.Offsets))
	copy(out, mask.Offsets)
	if steps == 0 {
		return HexMask{Offsets: out}, nil
	}
	present := make(map[Hex]bool, len(out)*2)
	frontier := make([]Hex, 0, len(out))
	for _, h := range out {
		if !present[h] {
			present[h] = true
			frontier = append(frontier, h)
		}
	}
	for t := 0; t < steps; t++ {
		next := make([]Hex, 0, len(frontier)*2)
		for _, h := range frontier {
			for _, d := range domain.HexDirs {
				n := h.Add(d)
				if !present[n] {
					present[n] = true
					out = append(out, n)
					next = append(next, n)
				}
			}
		}
		frontier = next
	}
	return HexMask{Offsets: out}, nil
}

// ConnectedHexPrefix returns a connected subset of mask containing tiles cells.
func ConnectedHexPrefix(mask HexMask, tiles int) (HexMask, error) {
	return mask.Prefix(tiles)
}

// ConnectedHexes verifies that a slice of Hex coordinates is unique and
// 6-neighbour connected on the hexagonal lattice.
func ConnectedHexes(hexes []Hex) bool {
	if len(hexes) == 0 {
		return true
	}
	all := make(map[Hex]bool, len(hexes))
	for _, h := range hexes {
		all[h] = true
	}
	if len(all) != len(hexes) {
		return false
	}
	seen := map[Hex]bool{hexes[0]: true}
	queue := []Hex{hexes[0]}
	for i := 0; i < len(queue); i++ {
		h := queue[i]
		for _, d := range domain.HexDirs {
			n := h.Add(d)
			if all[n] && !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return len(seen) == len(hexes)
}

// --- Compatibility wrappers for legacy Shape ([][]bool) API & tests ---

func hexMaskToShape(mask HexMask) Shape {
	radius := 0
	for _, o := range mask.Offsets {
		radius = max(radius, max(absInt(o.Q), absInt(o.R)))
	}
	n := 2*radius + 1
	out := grid[bool](n, n)
	for _, o := range mask.Offsets {
		out[o.R+radius][o.Q+radius] = true
	}
	return out
}

func shapeToHexMask(mask Shape) (HexMask, error) {
	if err := validateShape(mask); err != nil {
		return HexMask{}, err
	}
	c := len(mask) / 2
	offsets := make([]Hex, 0)
	for y, row := range mask {
		for x, on := range row {
			if on {
				offsets = append(offsets, Hex{Q: x - c, R: y - c})
			}
		}
	}
	return HexMask{Offsets: offsets}, nil
}

func GenerateShape(tiles int, seed int64) (Shape, error) {
	hm, err := GenerateHexMask(tiles, seed)
	if err != nil {
		return nil, err
	}
	return hexMaskToShape(hm), nil
}

func GenerateShapeForPlayers(tiles int, seed int64, players int) (Shape, error) {
	return GenerateShape(tiles, seed)
}

func ExpandShape(mask Shape, steps int) (Shape, error) {
	hm, err := shapeToHexMask(mask)
	if err != nil {
		return nil, err
	}
	expanded, err := ExpandHexMask(hm, steps)
	if err != nil {
		return nil, err
	}
	return hexMaskToShape(expanded), nil
}

func ExpandShapeForPlayers(mask Shape, steps, players int) (Shape, error) {
	return ExpandShape(mask, steps)
}

func validateShape(mask Shape) error {
	n := len(mask)
	if n < 1 || n%2 == 0 {
		return fmt.Errorf("shape must be an odd square")
	}
	for _, r := range mask {
		if len(r) != n {
			return fmt.Errorf("ragged shape")
		}
	}
	return nil
}

func ConnectedPrefix(mask Shape, tiles int) (Shape, error) {
	if err := validateShape(mask); err != nil {
		return nil, err
	}
	n := len(mask)
	if tiles < 0 {
		return nil, fmt.Errorf("negative tile count")
	}
	out := grid[bool](n, n)
	if tiles == 0 {
		return out, nil
	}
	r := n / 2
	if !mask[r][r] {
		return nil, fmt.Errorf("shape has no centre")
	}
	queue := []Hex{{}}
	visited := map[Hex]bool{{}: true}
	count := 0
	for len(queue) > 0 && count < tiles {
		h := queue[0]
		queue = queue[1:]
		out[h.R+r][h.Q+r] = true
		count++
		for _, d := range domain.HexDirs {
			nh := h.Add(d)
			xx, yy := nh.Q+r, nh.R+r
			if xx < 0 || yy < 0 || xx >= n || yy >= n || visited[nh] || !mask[yy][xx] {
				continue
			}
			visited[nh] = true
			queue = append(queue, nh)
		}
	}
	if count != tiles {
		return nil, fmt.Errorf("shape capacity smaller than %d", tiles)
	}
	return out, nil
}

func ConnectedPrefixForPlayers(mask Shape, tiles, players int) (Shape, error) {
	return ConnectedPrefix(mask, tiles)
}
