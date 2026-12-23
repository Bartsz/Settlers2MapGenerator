package internalmapmanipulation

import (
	"container/heap"
	"fmt"
	"math"
	"math/rand"

	domain "settlers2-final-go/DomainModel"
)

type hexQueueItem struct {
	h           Hex
	radius, tie int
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
	return q[i].h.Less(q[j].h)
}
func (q hexQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *hexQueue) Push(v any)   { *q = append(*q, v.(hexQueueItem)) }
func (q *hexQueue) Pop() any     { n := len(*q); v := (*q)[n-1]; *q = (*q)[:n-1]; return v }

// Shape is the legacy odd-square [][]bool mask kept for API/test compatibility.
type Shape = [][]bool

// GenerateHexMask builds a compact, 6-neighbour-connected hexagonal footprint
// centred at (0,0). Offsets are ordered outward so any prefix Offsets[:k] is connected.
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
	for len(offsets) < tiles {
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

// expandHexes grows base by steps hexagonal neighbour rings in deterministic BFS order.
func expandHexes(base []Hex, steps int) []Hex {
	out := make([]Hex, 0, len(base)*(1+steps))
	seen := make(map[Hex]bool, len(base)*2)
	frontier := make([]Hex, 0, len(base))
	for _, h := range base {
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
			frontier = append(frontier, h)
		}
	}
	for t := 0; t < steps; t++ {
		next := make([]Hex, 0, len(frontier)*2)
		for _, h := range frontier {
			for _, d := range domain.HexDirs {
				nh := h.Add(d)
				if !seen[nh] {
					seen[nh] = true
					out = append(out, nh)
					next = append(next, nh)
				}
			}
		}
		frontier = next
	}
	return out
}

// ExpandHexMask grows a HexMask by exact hexagonal neighbour rings.
func ExpandHexMask(mask HexMask, steps int) (HexMask, error) {
	if mask.Len() == 0 {
		return HexMask{}, fmt.Errorf("cannot expand empty hex mask")
	}
	if steps < 0 || steps > 16 {
		return HexMask{}, fmt.Errorf("invalid expansion %d", steps)
	}
	return HexMask{Offsets: expandHexes(mask.Offsets, steps)}, nil
}

// MineralTerrainHexMask expands an ore capacity mask by rings hex-neighbour rings.
func MineralTerrainHexMask(resource HexMask, rings int) (HexMask, error) {
	return ExpandHexMask(resource, rings)
}

// ConnectedHexes verifies that hexes are unique and 6-neighbour connected.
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
		for _, d := range domain.HexDirs {
			n := queue[i].Add(d)
			if all[n] && !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return len(seen) == len(hexes)
}

// growConnectedHexes greedily expands a connected set of count hexes from seed,
// picking at each step the eligible frontier hex with minimum score (ties broken
// by optional tieScore, then canonical Hex.Less order).
func growConnectedHexes(seed Hex, count int, allowed func(Hex) bool, score func(Hex) float64, tieDist func(Hex) int) ([]Hex, error) {
	result := make([]Hex, 1, count)
	result[0] = seed
	placed := map[Hex]bool{seed: true}
	for len(result) < count {
		best := math.MaxFloat64
		bestTie := math.MaxInt
		var winner Hex
		found := false
		for _, base := range result {
			for _, d := range domain.HexDirs {
				h := base.Add(d)
				if placed[h] || (allowed != nil && !allowed(h)) {
					continue
				}
				sc := score(h)
				td := 0
				if tieDist != nil {
					td = tieDist(h)
				}
				if !found || sc < best || (sc == best && (td < bestTie || (td == bestTie && h.Less(winner)))) {
					best, bestTie, winner, found = sc, td, h, true
				}
			}
		}
		if !found {
			return nil, fmt.Errorf("cannot grow connected %d-hex shape (%d placed)", count, len(result))
		}
		placed[winner] = true
		result = append(result, winner)
	}
	return result, nil
}

// --- Legacy Shape ([][]bool) compatibility adapters ---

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

func GenerateShape(tiles int, seed int64) (Shape, error) {
	hm, err := GenerateHexMask(tiles, seed)
	if err != nil {
		return nil, err
	}
	return hexMaskToShape(hm), nil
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

func MineralTerrainMask(resource Shape, rings, _ int) (Shape, error) {
	return ExpandShape(resource, rings)
}

func ConnectedPrefix(mask Shape, tiles int) (Shape, error) {
	if err := validateShape(mask); err != nil {
		return nil, err
	}
	if tiles < 0 {
		return nil, fmt.Errorf("negative tile count")
	}
	n := len(mask)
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
			if xx >= 0 && yy >= 0 && xx < n && yy < n && !visited[nh] && mask[yy][xx] {
				visited[nh] = true
				queue = append(queue, nh)
			}
		}
	}
	if count != tiles {
		return nil, fmt.Errorf("shape capacity smaller than %d", tiles)
	}
	return out, nil
}
