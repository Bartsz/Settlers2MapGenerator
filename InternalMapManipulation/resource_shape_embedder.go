package internalmapmanipulation

import (
	"fmt"

	domain "settlers2-final-go/DomainModel"
)

func playableHex(h Hex, width, height, players int) bool {
	p := h.ToOddR()
	if p.X < 0 || p.Y < 0 || p.X >= width || p.Y >= height {
		return false
	}
	if players == 2 || players == 4 {
		return true
	}
	center := domain.MapCenterHex(width, height)
	r := domain.CircularRadius(width, height)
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

func inInnerNoResourceHex(h Hex, width, height, players, innerDiameter int) bool {
	if !domain.IsCircularSymmetry(players) || innerDiameter <= 0 {
		return false
	}
	return domain.InInnerNoResourceCircle(h, domain.MapCenterHex(width, height), innerDiameter)
}

func embedPoints(m *domain.MapData, pts []Point, allowed func(Point) bool, write func(Point) error) error {
	if len(pts) == 0 {
		return fmt.Errorf("empty placement footprint")
	}
	for _, p := range pts {
		if !m.InBounds(p.X, p.Y) {
			return fmt.Errorf("shape outside map at (%d,%d)", p.X, p.Y)
		}
		if allowed != nil && !allowed(p) {
			return fmt.Errorf("shape collision at (%d,%d)", p.X, p.Y)
		}
	}
	for _, p := range pts {
		if err := write(p); err != nil {
			return err
		}
	}
	return nil
}

func EmbedTextureHex(m *domain.MapData, mask HexMask, origin Hex, t domain.TextureType) error {
	return embedPoints(m, mask.PointsAt(origin), nil, func(p Point) error { return m.SetTexture(p.X, p.Y, t) })
}

func EmbedResourceHex(m *domain.MapData, mask HexMask, origin Hex, t domain.ResourceType) error {
	return m.MergeResourceHex(t, mask, origin)
}

func EmbedLakeHex(m *domain.MapData, mask HexMask, origin Hex) error {
	return embedPoints(m, mask.PointsAt(origin), func(p Point) bool {
		return m.Textures[p.Y][p.X] == domain.TextureMeadow && m.Resources[p.Y][p.X] == domain.ResourceNone && m.Animals[p.Y][p.X] == domain.AnimalNone
	}, func(p Point) error { return m.SetTexture(p.X, p.Y, domain.TextureWater) })
}

func EmbedForestHex(m *domain.MapData, mask HexMask, origin Hex) error {
	return embedPoints(m, mask.PointsAt(origin), func(p Point) bool {
		return m.Textures[p.Y][p.X] == domain.TextureMeadow && m.Resources[p.Y][p.X] == domain.ResourceNone
	}, func(p Point) error {
		return m.SetResource(p.X, p.Y, domain.ResourceTree1+domain.ResourceType((p.X*3+p.Y*11)&7))
	})
}

func EmbedAnimalsHex(m *domain.MapData, mask HexMask, origin Hex) error {
	return embedPoints(m, mask.PointsAt(origin), func(p Point) bool {
		return m.Textures[p.Y][p.X] == domain.TextureMeadow && m.Animals[p.Y][p.X] == domain.AnimalNone && m.Resources[p.Y][p.X].IsTree()
	}, func(p Point) error { m.Animals[p.Y][p.X] = domain.AnimalRabbit; return nil })
}

func EmbedSurfaceStonesHex(m *domain.MapData, mask HexMask, origin Hex) error {
	return embedPoints(m, mask.PointsAt(origin), func(p Point) bool {
		return m.Textures[p.Y][p.X] == domain.TextureRocky && m.Resources[p.Y][p.X] == domain.ResourceNone && m.Animals[p.Y][p.X] == domain.AnimalNone
	}, func(p Point) error { return m.SetResource(p.X, p.Y, domain.ResourceSurfaceStone6) })
}

// --- Legacy Shape ([][]bool) compatibility wrappers ---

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

func embedShape(m *domain.MapData, shape Shape, origin Point, allowed func(Point) bool, write func(Point) error) error {
	pts, err := ShapePoints(shape, origin)
	if err != nil {
		return err
	}
	return embedPoints(m, pts, allowed, write)
}

func EmbedTexture(m *domain.MapData, shape Shape, origin Point, t domain.TextureType) error {
	return embedShape(m, shape, origin, nil, func(p Point) error { return m.SetTexture(p.X, p.Y, t) })
}

func EmbedResource(m *domain.MapData, shape Shape, origin Point, t domain.ResourceType) error {
	return m.MergeResource(t, shape, origin)
}

func EmbedForest(m *domain.MapData, shape Shape, origin Point) error {
	return embedShape(m, shape, origin, func(p Point) bool {
		return m.Textures[p.Y][p.X] == domain.TextureMeadow && m.Resources[p.Y][p.X] == domain.ResourceNone
	}, func(p Point) error {
		return m.SetResource(p.X, p.Y, domain.ResourceTree1+domain.ResourceType((p.X*3+p.Y*11)&7))
	})
}

func EmbedAnimals(m *domain.MapData, shape Shape, origin Point) error {
	return embedShape(m, shape, origin, func(p Point) bool {
		return m.Textures[p.Y][p.X] == domain.TextureMeadow && m.Animals[p.Y][p.X] == domain.AnimalNone && m.Resources[p.Y][p.X].IsTree()
	}, func(p Point) error { m.Animals[p.Y][p.X] = domain.AnimalRabbit; return nil })
}

func EmbedSurfaceStones(m *domain.MapData, shape Shape, origin Point) error {
	return embedShape(m, shape, origin, func(p Point) bool {
		return m.Textures[p.Y][p.X] == domain.TextureRocky && m.Resources[p.Y][p.X] == domain.ResourceNone && m.Animals[p.Y][p.X] == domain.AnimalNone
	}, func(p Point) error { return m.SetResource(p.X, p.Y, domain.ResourceSurfaceStone6) })
}
