package internalmapmanipulation

import (
	"fmt"
	"math"

	domain "settlers2-final-go/DomainModel"
)

// RotateHexMask rotates a connected HexMask about (0,0) in physical hexagonal
// coordinates. Multiples of 60 degrees use exact cube rotation with zero
// rounding or repair. Non-lattice angles (such as 72-degree increments for
// five players) use CubeRound and deterministic connected frontier repair in
// physical hex space, preserving exact tile count and 6-neighbour connectivity.
func RotateHexMask(degrees float64, original HexMask) (HexMask, error) {
	if original.Len() == 0 {
		return HexMask{}, fmt.Errorf("cannot rotate empty hex mask")
	}
	// Exact lattice automorphism for any multiple of 60 degrees.
	stepsFloat := degrees / 60.0
	stepsRounded := math.Round(stepsFloat)
	if math.Abs(stepsFloat-stepsRounded) < 1e-9 {
		return original.Rotate60(int(stepsRounded)), nil
	}

	angle := degrees * math.Pi / 180
	sn, cs := math.Sin(angle), math.Cos(angle)
	type floatPoint struct{ x, y float64 }
	ideal := make([]floatPoint, 0, original.Len())
	unique := make(map[Hex]bool, original.Len())
	rounded := make([]Hex, 0, original.Len())
	for _, o := range original.Offsets {
		px, py := domain.HexToPixel(o)
		rx, ry := px*cs-py*sn, px*sn+py*cs
		ideal = append(ideal, floatPoint{rx, ry})
		h := domain.PixelToHex(rx, ry)
		if !unique[h] {
			unique[h] = true
			rounded = append(rounded, h)
		}
	}
	if len(rounded) == len(ideal) && ConnectedHexes(rounded) {
		return HexMask{Offsets: rounded}, nil
	}

	// Deterministic connected frontier repair closest to the ideally rotated
	// physical hex centres.
	var seed Hex
	closest := math.MaxFloat64
	for _, h := range rounded {
		px, py := domain.HexToPixel(h)
		d := px*px + py*py
		if d < closest || (d == closest && (h.R < seed.R || (h.R == seed.R && h.Q < seed.Q))) {
			closest, seed = d, h
		}
	}
	selected := []Hex{seed}
	used := map[Hex]bool{seed: true}
	scores := make(map[Hex]float64)
	score := func(h Hex) float64 {
		if v, ok := scores[h]; ok {
			return v
		}
		px, py := domain.HexToPixel(h)
		best := math.MaxFloat64
		for _, q := range ideal {
			dx, dy := px-q.x, py-q.y
			d := dx*dx + dy*dy
			if d < best {
				best = d
			}
		}
		scores[h] = best
		return best
	}
	for len(selected) < len(ideal) {
		best := math.MaxFloat64
		var winner Hex
		found := false
		for _, base := range selected {
			for _, d := range domain.HexDirs {
				h := base.Add(d)
				if used[h] {
					continue
				}
				v := score(h)
				hRad := domain.HexRadiusSq(h, Hex{})
				wRad := domain.HexRadiusSq(winner, Hex{})
				if !found || v < best || (v == best && (hRad < wRad || (hRad == wRad && (h.R < winner.R || (h.R == winner.R && h.Q < winner.Q))))) {
					best, winner, found = v, h, true
				}
			}
		}
		if !found {
			return HexMask{}, fmt.Errorf("could not repair rotated hex mask")
		}
		used[winner] = true
		selected = append(selected, winner)
	}
	if len(selected) != len(ideal) || !ConnectedHexes(selected) {
		return HexMask{}, fmt.Errorf("rotation hex mask count/connectivity mismatch")
	}
	return HexMask{Offsets: selected}, nil
}

// RotateMask rotates a legacy Shape ([][]bool) via native hexagonal rotation.
func RotateMask(degrees float64, original Shape) (Shape, error) {
	hm, err := shapeToHexMask(original)
	if err != nil {
		return nil, err
	}
	rot, err := RotateHexMask(degrees, hm)
	if err != nil {
		return nil, err
	}
	return hexMaskToShape(rot), nil
}
