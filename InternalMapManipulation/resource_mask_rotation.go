package internalmapmanipulation

import (
	"fmt"
	"math"

	domain "settlers2-final-go/DomainModel"
)

// RotateHexMask rotates a connected HexMask about (0,0) in physical hexagonal
// coordinates. Multiples of 60 degrees use exact cube rotation; other angles
// (e.g. 72° for 5p) use CubeRound plus connected frontier repair.
func RotateHexMask(degrees float64, original HexMask) (HexMask, error) {
	if original.Len() == 0 {
		return HexMask{}, fmt.Errorf("cannot rotate empty hex mask")
	}
	stepsFloat := degrees / 60.0
	if stepsRounded := math.Round(stepsFloat); math.Abs(stepsFloat-stepsRounded) < 1e-9 {
		return original.Rotate60(int(stepsRounded)), nil
	}

	angle := degrees * math.Pi / 180
	sn, cs := math.Sin(angle), math.Cos(angle)
	type fpt struct{ x, y float64 }
	ideal := make([]fpt, 0, original.Len())
	unique := make(map[Hex]bool, original.Len())
	rounded := make([]Hex, 0, original.Len())
	for _, o := range original.Offsets {
		px, py := domain.HexToPixel(o)
		rx, ry := px*cs-py*sn, px*sn+py*cs
		ideal = append(ideal, fpt{rx, ry})
		if h := domain.PixelToHex(rx, ry); !unique[h] {
			unique[h] = true
			rounded = append(rounded, h)
		}
	}
	if len(rounded) == len(ideal) && ConnectedHexes(rounded) {
		return HexMask{Offsets: rounded}, nil
	}

	var seed Hex
	closest := math.MaxFloat64
	for _, h := range rounded {
		px, py := domain.HexToPixel(h)
		if d := px*px + py*py; d < closest || (d == closest && h.Less(seed)) {
			closest, seed = d, h
		}
	}
	scores := make(map[Hex]float64)
	score := func(h Hex) float64 {
		if v, ok := scores[h]; ok {
			return v
		}
		px, py := domain.HexToPixel(h)
		best := math.MaxFloat64
		for _, q := range ideal {
			dx, dy := px-q.x, py-q.y
			if d := dx*dx + dy*dy; d < best {
				best = d
			}
		}
		scores[h] = best
		return best
	}
	selected, err := growConnectedHexes(seed, len(ideal), nil, score, func(h Hex) int { return domain.HexRadiusSq(h, Hex{}) })
	if err != nil {
		return HexMask{}, err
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
