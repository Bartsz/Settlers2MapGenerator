package internalmapmanipulation

import (
	"fmt"

	domain "settlers2-final-go/DomainModel"
)

// ShapePoints converts a legacy odd-square Shape centred at centre to Points.
func ShapePoints(shape Shape, centre Point) ([]Point, error) {
	if err := validateShape(shape); err != nil {
		return nil, err
	}
	r := len(shape) / 2
	out := make([]Point, 0)
	for y, row := range shape {
		for x, on := range row {
			if on {
				out = append(out, Point{X: centre.X + x - r, Y: centre.Y + y - r})
			}
		}
	}
	return out, nil
}

// ValidatePlacement validates a legacy Shape at odd-r point at.
func ValidatePlacement(m *domain.MapData, mask Shape, at Point, predicate func(x, y int) bool) error {
	pts, err := ShapePoints(mask, at)
	if err != nil {
		return err
	}
	for _, p := range pts {
		if p.X < 0 || p.Y < 0 || p.X >= m.Width || p.Y >= m.Height {
			return fmt.Errorf("shape outside map at %v", p)
		}
		if predicate != nil && !predicate(p.X, p.Y) {
			return fmt.Errorf("shape collision at (%d,%d)", p.X, p.Y)
		}
	}
	return nil
}

// ValidateHexPlacement validates all cells of a HexMask anchored at origin.
func ValidateHexPlacement(m *domain.MapData, mask HexMask, origin Hex, predicate func(Hex) bool) error {
	if mask.Len() == 0 {
		return fmt.Errorf("empty hex mask")
	}
	for _, o := range mask.Offsets {
		h := origin.Add(o)
		p := h.ToOddR()
		if p.X < 0 || p.Y < 0 || p.X >= m.Width || p.Y >= m.Height {
			return fmt.Errorf("hex shape outside map at (%d,%d)", p.X, p.Y)
		}
		if predicate != nil && !predicate(h) {
			return fmt.Errorf("hex shape collision at (%d,%d)", p.X, p.Y)
		}
	}
	return nil
}

func playableHex(h Hex, width, height, players int) bool {
	p := h.ToOddR()
	if p.X < 0 || p.Y < 0 || p.X >= width || p.Y >= height {
		return false
	}
	if players == 2 || players == 4 {
		return true
	}
	center := domain.MapCenterHex(width, height)
	r := domain.CircularRadius(width)
	return domain.HexRadiusSq(h, center) <= r*r
}

func playablePoint(x, y, width, height, players int) bool {
	if x < 0 || y < 0 || x >= width || y >= height {
		return false
	}
	if players == 2 || players == 4 {
		return true
	}
	return playableHex(domain.HexFromOddR(x, y), width, height, players)
}
