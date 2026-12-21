package internalmapmanipulation

import (
	"fmt"

	domain "settlers2-final-go/DomainModel"
)

func embedHexMask(m *domain.MapData, mask HexMask, origin Hex, allowed func(Hex) bool, write func(Point) error) error {
	if err := ValidateHexPlacement(m, mask, origin, allowed); err != nil {
		return err
	}
	for _, o := range mask.Offsets {
		p := origin.Add(o).ToOddR()
		if err := write(p); err != nil {
			return err
		}
	}
	return nil
}

func EmbedTextureHex(m *domain.MapData, mask HexMask, origin Hex, t domain.TextureType) error {
	return embedHexMask(m, mask, origin, nil, func(p Point) error { return m.SetTexture(p.X, p.Y, t) })
}

func EmbedResourceHex(m *domain.MapData, mask HexMask, origin Hex, t domain.ResourceType) error {
	return m.MergeResourceHex(t, mask, origin)
}

func EmbedLakeHex(m *domain.MapData, mask HexMask, origin Hex) error {
	return embedHexMask(m, mask, origin, func(h Hex) bool {
		p := h.ToOddR()
		return m.Textures[p.Y][p.X] == domain.TextureMeadow && m.Resources[p.Y][p.X] == domain.ResourceNone && m.Animals[p.Y][p.X] == domain.AnimalNone
	}, func(p Point) error { return m.SetTexture(p.X, p.Y, domain.TextureWater) })
}

func EmbedForestHex(m *domain.MapData, mask HexMask, origin Hex) error {
	return embedHexMask(m, mask, origin, func(h Hex) bool {
		p := h.ToOddR()
		return m.Textures[p.Y][p.X] == domain.TextureMeadow && m.Resources[p.Y][p.X] == domain.ResourceNone
	}, func(p Point) error {
		return m.SetResource(p.X, p.Y, domain.ResourceTree1+domain.ResourceType((p.X*3+p.Y*11)&7))
	})
}

func EmbedAnimalsHex(m *domain.MapData, mask HexMask, origin Hex) error {
	return embedHexMask(m, mask, origin, func(h Hex) bool {
		p := h.ToOddR()
		return m.Textures[p.Y][p.X] == domain.TextureMeadow && m.Animals[p.Y][p.X] == domain.AnimalNone && m.Resources[p.Y][p.X] >= domain.ResourceTree1 && m.Resources[p.Y][p.X] <= domain.ResourceTree8
	}, func(p Point) error { m.Animals[p.Y][p.X] = domain.AnimalRabbit; return nil })
}

func EmbedSurfaceStonesHex(m *domain.MapData, mask HexMask, origin Hex) error {
	return embedHexMask(m, mask, origin, func(h Hex) bool {
		p := h.ToOddR()
		return m.Textures[p.Y][p.X] == domain.TextureRocky && m.Resources[p.Y][p.X] == domain.ResourceNone && m.Animals[p.Y][p.X] == domain.AnimalNone
	}, func(p Point) error { return m.SetResource(p.X, p.Y, domain.ResourceSurfaceStone6) })
}

// --- Legacy Shape ([][]bool) wrappers for compatibility ---

func embedMask(m *domain.MapData, mask Shape, origin Point, allowed func(int, int) bool, write func(int, int) error) error {
	if err := ValidatePlacement(m, mask, origin, allowed); err != nil {
		return err
	}
	pts, _ := ShapePoints(mask, origin)
	for _, p := range pts {
		if err := write(p.X, p.Y); err != nil {
			return err
		}
	}
	return nil
}

func EmbedTexture(m *domain.MapData, shape Shape, origin Point, t domain.TextureType) error {
	return embedMask(m, shape, origin, nil, func(x, y int) error { return m.SetTexture(x, y, t) })
}
func EmbedResource(m *domain.MapData, shape Shape, origin Point, t domain.ResourceType) error {
	return m.MergeResource(t, shape, origin)
}
func EmbedLake(m *domain.MapData, shape Shape, origin Point) error {
	return embedMask(m, shape, origin, func(x, y int) bool {
		return m.Textures[y][x] == domain.TextureMeadow && m.Resources[y][x] == domain.ResourceNone && m.Animals[y][x] == domain.AnimalNone
	}, func(x, y int) error { return m.SetTexture(x, y, domain.TextureWater) })
}
func EmbedForest(m *domain.MapData, shape Shape, origin Point) error {
	return embedMask(m, shape, origin, func(x, y int) bool {
		return m.Textures[y][x] == domain.TextureMeadow && m.Resources[y][x] == domain.ResourceNone
	}, func(x, y int) error {
		return m.SetResource(x, y, domain.ResourceTree1+domain.ResourceType((x*3+y*11)&7))
	})
}
func EmbedAnimals(m *domain.MapData, shape Shape, origin Point) error {
	return embedMask(m, shape, origin, func(x, y int) bool {
		return m.Textures[y][x] == domain.TextureMeadow && m.Animals[y][x] == domain.AnimalNone && m.Resources[y][x] >= domain.ResourceTree1 && m.Resources[y][x] <= domain.ResourceTree8
	}, func(x, y int) error { m.Animals[y][x] = domain.AnimalRabbit; return nil })
}
func EmbedSurfaceStones(m *domain.MapData, shape Shape, origin Point) error {
	return embedMask(m, shape, origin, func(x, y int) bool {
		return m.Textures[y][x] == domain.TextureRocky && m.Resources[y][x] == domain.ResourceNone && m.Animals[y][x] == domain.AnimalNone
	}, func(x, y int) error { return m.SetResource(x, y, domain.ResourceSurfaceStone6) })
}
func EnsureMineTerrain(m *domain.MapData, shape Shape, origin Point) error {
	expanded, err := ExpandShape(shape, 1)
	if err != nil {
		return err
	}
	if err := ValidatePlacement(m, expanded, origin, func(x, y int) bool {
		return m.Textures[y][x] == domain.TextureMeadow && m.Resources[y][x] == domain.ResourceNone && m.Animals[y][x] == domain.AnimalNone
	}); err != nil {
		return fmt.Errorf("mine terrain: %w", err)
	}
	return EmbedTexture(m, expanded, origin, domain.TextureMountain)
}
