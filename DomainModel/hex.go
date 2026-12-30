package domainmodel

import (
	"fmt"
	"math"
)

// Sqrt3Over2 is the vertical row spacing (sqrt(3)/2) of a regular pointy-top
// hexagonal grid with unit horizontal column spacing, matching Settlers II SWD.
const Sqrt3Over2 = 0.86602540378443864676372317075294

// Hex represents an axial hexagonal coordinate (Q, R) with implicit S = -Q - R.
// All internal geometry, masks, distances, sectors and exact rotations operate
// in this space and convert to/from Settlers II odd-r (X, Y) at grid boundaries.
type Hex struct {
	Q, R int
}

// HexDirs are the six unit neighbour vectors in axial space, ordered clockwise
// in Y-down map coordinates: E, SE, SW, W, NW, NE.
var HexDirs = [6]Hex{
	{1, 0},
	{0, 1},
	{-1, 1},
	{-1, 0},
	{0, -1},
	{1, -1},
}

func (h Hex) S() int            { return -h.Q - h.R }
func (h Hex) Add(o Hex) Hex     { return Hex{Q: h.Q + o.Q, R: h.R + o.R} }
func (h Hex) Sub(o Hex) Hex     { return Hex{Q: h.Q - o.Q, R: h.R - o.R} }
func (h Hex) Less(o Hex) bool   { return h.R < o.R || (h.R == o.R && h.Q < o.Q) }
func (h Hex) Neighbors() [6]Hex { return [6]Hex{h.Add(HexDirs[0]), h.Add(HexDirs[1]), h.Add(HexDirs[2]), h.Add(HexDirs[3]), h.Add(HexDirs[4]), h.Add(HexDirs[5])} }

// HexFromOddR converts a Settlers II SWD odd-r offset coordinate (x, y) to axial Hex.
// Odd rows (y&1 == 1) are shifted right by +0.5 in physical space.
func HexFromOddR(x, y int) Hex {
	return Hex{Q: x - (y-(y&1))>>1, R: y}
}

// HexFromPoint converts an odd-r Point to axial Hex.
func HexFromPoint(p Point) Hex {
	return HexFromOddR(p.X, p.Y)
}

// ToOddR converts an axial Hex back to Settlers II odd-r (x, y) coordinates.
func (h Hex) ToOddR() Point {
	return Point{X: h.Q + (h.R-(h.R&1))>>1, Y: h.R}
}

// OddRNeighbors returns the six true Settlers II odd-r neighbours of p.
func OddRNeighbors(p Point) [6]Point {
	h := HexFromPoint(p)
	var out [6]Point
	for i, d := range HexDirs {
		out[i] = h.Add(d).ToOddR()
	}
	return out
}

// HexDist returns the exact hexagonal step distance between a and b.
func HexDist(a, b Hex) int {
	dq := a.Q - b.Q
	dr := a.R - b.R
	ds := dq + dr
	if dq < 0 {
		dq = -dq
	}
	if dr < 0 {
		dr = -dr
	}
	if ds < 0 {
		ds = -ds
	}
	return max(dq, max(dr, ds))
}

// OddRHexDist returns the exact hexagonal step distance between two odd-r points.
func OddRHexDist(a, b Point) int {
	return HexDist(HexFromPoint(a), HexFromPoint(b))
}

// HexRadiusSq returns the exact squared physical Euclidean distance between h
// and center in unit hex spacing: dq^2 + dq*dr + dr^2. This integer quantity is
// strictly invariant under all 60-degree rotations and lattice reflections.
func HexRadiusSq(h, center Hex) int {
	dq := h.Q - center.Q
	dr := h.R - center.R
	return dq*dq + dq*dr + dr*dr
}

// HexToPixel converts an axial Hex to physical 2D Cartesian coordinates where
// adjacent hex centres are at unit Euclidean distance.
func HexToPixel(h Hex) (float64, float64) {
	return float64(h.Q) + 0.5*float64(h.R), float64(h.R) * Sqrt3Over2
}

// OddRToPixel converts an odd-r map coordinate to physical 2D coordinates.
func OddRToPixel(p Point) (float64, float64) {
	return float64(p.X) + 0.5*float64(p.Y&1), float64(p.Y) * Sqrt3Over2
}

// PixelToHex rounds a physical 2D point to its nearest axial Hex via cube rounding.
func PixelToHex(px, py float64) Hex {
	rf := py / Sqrt3Over2
	qf := px - 0.5*rf
	return CubeRound(qf, rf)
}

// CubeRound rounds fractional axial coordinates to the nearest valid integer Hex.
func CubeRound(qf, rf float64) Hex {
	sf := -qf - rf
	q := math.Round(qf)
	r := math.Round(rf)
	s := math.Round(sf)
	dq := math.Abs(q - qf)
	dr := math.Abs(r - rf)
	ds := math.Abs(s - sf)
	if dq > dr && dq > ds {
		q = -r - s
	} else if dr > ds {
		r = -q - s
	}
	return Hex{Q: int(q), R: int(r)}
}

// Rotate60 rotates h around center by steps*60 degrees clockwise in Y-down
// physical space. This is an exact automorphism of the hexagonal lattice.
func (h Hex) Rotate60(center Hex, steps int) Hex {
	steps = ((steps % 6) + 6) % 6
	dq := h.Q - center.Q
	dr := h.R - center.R
	for i := 0; i < steps; i++ {
		dq, dr = -dr, dq+dr
	}
	return Hex{Q: center.Q + dq, R: center.R + dr}
}

// ReflectX mirrors h horizontally across the vertical physical axis through center.
func (h Hex) ReflectX(center Hex) Hex {
	dq := h.Q - center.Q
	dr := h.R - center.R
	ds := -dq - dr
	return Hex{Q: center.Q + ds, R: center.R + dr}
}

// ReflectY mirrors h vertically across the horizontal physical axis through center.
func (h Hex) ReflectY(center Hex) Hex {
	dq := h.Q - center.Q
	dr := h.R - center.R
	ds := -dq - dr
	return Hex{Q: center.Q - ds, R: center.R - dr}
}

// HexMask is a connected footprint stored as relative axial offsets from (0,0).
// Offsets are ordered deterministically outward from the centre so any prefix
// Offsets[:k] remains connected.
type HexMask struct {
	Offsets []Hex
}

func (m HexMask) Len() int { return len(m.Offsets) }

// HexesAt translates all mask offsets onto the given centre Hex.
func (m HexMask) HexesAt(center Hex) []Hex {
	out := make([]Hex, len(m.Offsets))
	for i, o := range m.Offsets {
		out[i] = center.Add(o)
	}
	return out
}

// PointsAt translates all mask offsets onto center and converts to odd-r Points.
func (m HexMask) PointsAt(center Hex) []Point {
	out := make([]Point, len(m.Offsets))
	for i, o := range m.Offsets {
		out[i] = center.Add(o).ToOddR()
	}
	return out
}

// Rotate60 returns an exact 60*steps-degree rotated copy of the mask.
func (m HexMask) Rotate60(steps int) HexMask {
	out := make([]Hex, len(m.Offsets))
	for i, o := range m.Offsets {
		out[i] = o.Rotate60(Hex{}, steps)
	}
	return HexMask{Offsets: out}
}

// Prefix returns the first count connected offsets of the mask.
func (m HexMask) Prefix(count int) (HexMask, error) {
	if count < 0 || count > len(m.Offsets) {
		return HexMask{}, fmt.Errorf("invalid hex mask prefix count %d (len %d)", count, len(m.Offsets))
	}
	if count == 0 {
		return HexMask{}, nil
	}
	out := make([]Hex, count)
	copy(out, m.Offsets[:count])
	return HexMask{Offsets: out}, nil
}

// CircularOuterMarginRows is the minimum number of outer-border rows added
// beyond the playable hex disk on both top and bottom of circular maps so the
// playable circle is centered with a clean border on all four sides.
const CircularOuterMarginRows = 4

// CircularMountainBorderWidth is the thickness (in physical hex units) of the
// mountain ring immediately outside the playable circular disk before the
// outer snow terrain begins.
const CircularMountainBorderWidth = 2

// MapDimensions computes the SWD (width, height) for a given logical size and
// player count without creating a taller-than-wide map (which causes an unused
// right-hand strip in square-canvas Settlers II editors):
//   - Circular maps (3/5/6p): odd square ((size + 2*CircularOuterMarginRows) x
//     (size + 2*CircularOuterMarginRows)). The playable area is an exact
//     physical hex disk centered with an outer mountain margin on all sides.
//   - 2-player maps: even square (size x size) so (x,y)->(W-1-x, H-1-y) is an
//     exact 180-degree odd-r hex lattice automorphism.
//   - 4-player maps: even width = size, odd height = size - 1 so horizontal
//     and vertical mirrors preserve odd-r row parity and all 6 hex neighbours.
func MapDimensions(diameter, players int) (width, height int) {
	if players == 3 || players == 5 || players == 6 {
		s := diameter + 2*CircularOuterMarginRows
		return s, s
	}
	if players == 4 {
		return diameter, diameter - 1
	}
	return diameter, diameter
}

// MapCenterHex returns the central axial Hex of a circular map with odd dimensions.
func MapCenterHex(width, height int) Hex {
	return HexFromOddR((width-1)/2, (height-1)/2)
}

// IsCircularSymmetry reports whether players uses a circular map layout (3, 5 or 6 players).
func IsCircularSymmetry(players int) bool {
	return players == 3 || players == 5 || players == 6
}

// CircularRadius returns the largest integer physical hex radius whose disk
// around MapCenterHex fits within a width x height odd-r map while leaving at
// least CircularOuterMarginRows of outer mountains on top and bottom.
func CircularRadius(width, height int) int {
	rx := float64((width-1)/2 - CircularOuterMarginRows)
	ry := float64((height-1)/2-CircularOuterMarginRows) * Sqrt3Over2
	return int(math.Floor(math.Min(rx, ry)))
}

// MaxInnerNoResourceDiameter returns the maximum allowed inner resource-free
// circle diameter in tiles (70% of the circular playable disk diameter) for
// circular symmetries, or 0 for non-circular symmetries.
func MaxInnerNoResourceDiameter(playableDiameter, players int) int {
	if !IsCircularSymmetry(players) {
		return 0
	}
	w, h := MapDimensions(playableDiameter, players)
	return (2 * CircularRadius(w, h) * 70) / 100
}

// DefaultInnerNoResourceDiameter returns the default inner resource-free circle
// diameter in tiles (10% of the circular playable disk diameter) for circular
// symmetries, or 0 for non-circular symmetries.
func DefaultInnerNoResourceDiameter(playableDiameter, players int) int {
	if !IsCircularSymmetry(players) {
		return 0
	}
	w, h := MapDimensions(playableDiameter, players)
	return (2 * CircularRadius(w, h) * 10) / 100
}

// InInnerNoResourceCircle reports whether h lies inside the centered inner
// exclusion disk of diameter innerDiameter (in physical hex tiles).
// A diameter of 0 disables the exclusion zone.
func InInnerNoResourceCircle(h, center Hex, innerDiameter int) bool {
	if innerDiameter <= 0 {
		return false
	}
	return 4*HexRadiusSq(h, center) <= innerDiameter*innerDiameter
}

// HexSextant partitions the entire hexagonal plane (except center itself, which
// returns -1) into six exact 60-degree wedges centered on 0°, 60°, 120°, 180°,
// 240°, 300°. Rotate60(center, 1) maps sextant k bijectively onto (k+1)%6.
func HexSextant(h, center Hex) int {
	dq := h.Q - center.Q
	dr := h.R - center.R
	ds := -dq - dr
	if dq == 0 && dr == 0 {
		return -1
	}
	switch {
	case dq > dr && dr >= ds:
		return 0 // [-30°, +30°)
	case dr >= dq && dq > ds:
		return 1 // [+30°, +90°)
	case dr > ds && ds >= dq:
		return 2 // [+90°, +150°)
	case ds >= dr && dr > dq:
		return 3 // [+150°, -150°)
	case ds > dq && dq >= dr:
		return 4 // [-150°, -90°)
	default: // dq >= ds && ds > dr
		return 5 // [-90°, -30°)
	}
}

// HexTriant partitions the hexagonal plane (except center, -1) into three exact
// 120-degree wedges centered on 0°, 120°, 240°. Rotate60(center, 2) maps triant
// k bijectively onto (k+1)%3.
func HexTriant(h, center Hex) int {
	dq := h.Q - center.Q
	dr := h.R - center.R
	ds := -dq - dr
	if dq == 0 && dr == 0 {
		return -1
	}
	if dq > 0 && ds <= 0 {
		return 0 // [-60°, +60°)
	}
	if dr > 0 && dq <= 0 {
		return 1 // [+60°, 180°)
	}
	return 2 // [-180°, -60°)
}
