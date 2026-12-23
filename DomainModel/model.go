package domainmodel

import (
	"fmt"
	"math"
)

// Point uses the native SWD odd-r (x, y) coordinate space.
type Point struct{ X, Y int }

// SWDTexture represents raw Settlers II WLD/SWD triangle texture IDs
// (lower 6 bits of layers 1 and 2). Reference:
// https://settlers2.net/documentation/world-map-file-format-wldswd/
type SWDTexture byte

const (
	SWDTextureSavannah        SWDTexture = 0x00 // 0: Savannah (buildable)
	SWDTextureMountain1       SWDTexture = 0x01 // 1: Mountain 1 (mineable)
	SWDTextureSnow            SWDTexture = 0x02 // 2: Snow (impassable)
	SWDTextureSwamp           SWDTexture = 0x03 // 3: Swamp (impassable)
	SWDTextureDesert1         SWDTexture = 0x04 // 4: Desert 1 (roads/flags)
	SWDTextureWater           SWDTexture = 0x05 // 5: Water (navigable)
	SWDTextureWaterShallow    SWDTexture = 0x06 // 6: Water (non-navigable)
	SWDTextureDesert2         SWDTexture = 0x07 // 7: Desert 2 (roads/flags)
	SWDTextureMeadow1         SWDTexture = 0x08 // 8: Meadow 1 (buildable)
	SWDTextureMeadow2         SWDTexture = 0x09 // 9: Meadow 2 (buildable)
	SWDTextureMeadow3         SWDTexture = 0x0A // 10: Meadow 3 (buildable)
	SWDTextureMountain2       SWDTexture = 0x0B // 11: Mountain 2 (mineable)
	SWDTextureMountain3       SWDTexture = 0x0C // 12: Mountain 3 (mineable)
	SWDTextureMountain4       SWDTexture = 0x0D // 13: Mountain 4 (mineable)
	SWDTextureSteppe          SWDTexture = 0x0E // 14: Steppe (buildable)
	SWDTextureFlowerMeadow    SWDTexture = 0x0F // 15: Flower meadow (buildable)
	SWDTextureLava1           SWDTexture = 0x10 // 16: Lava 1 (impassable)
	SWDTextureMagenta         SWDTexture = 0x11 // 17: Unused/magenta editor slot
	SWDTextureMountainMeadow  SWDTexture = 0x12 // 18: Mountain meadow (buildable)
	SWDTextureWaterImpassable SWDTexture = 0x13 // 19: Water (impassable)
	SWDTextureLava2           SWDTexture = 0x14 // 20: Lava 2 (impassable)
	SWDTextureLava3           SWDTexture = 0x15 // 21: Lava 3 (impassable)
	SWDTextureLava4           SWDTexture = 0x16 // 22: Lava 4 (impassable)
	SWDTextureMountainAlt     SWDTexture = 0x22 // 34: Alternate mountain
)

const (
	SWDTextureIDMask     byte = 0x3F
	SWDTextureHarborFlag byte = 0x40
)

// TextureType classifies an entire cell for terrain design. SWD encodes two
// separate triangles per cell; TextureTriangles retains their exact values.
type TextureType uint8

const (
	TextureMeadow TextureType = iota
	TextureMountain
	TextureRocky // buildable road/desert texture for surface stones
	TextureWater
	TextureSnow
	TextureMixed
	TextureOther
)

type TextureTriangles struct{ Upper, Lower byte }

type ResourceType uint8

const (
	ResourceNone ResourceType = iota
	ResourceCoal
	ResourceIron
	ResourceGold
	ResourceGranite
	ResourceFish
	ResourceUndergroundWater
	ResourceSurfaceStone1
	ResourceSurfaceStone2
	ResourceSurfaceStone3
	ResourceSurfaceStone4
	ResourceSurfaceStone5
	ResourceSurfaceStone6
	ResourceTree1
	ResourceTree2
	ResourceTree3
	ResourceTree4
	ResourceTree5
	ResourceTree6
	ResourceTree7
	ResourceTree8
)

func (r ResourceType) IsOre() bool          { return r >= ResourceCoal && r <= ResourceGranite }
func (r ResourceType) IsSurfaceStone() bool { return r >= ResourceSurfaceStone1 && r <= ResourceSurfaceStone6 }
func (r ResourceType) IsTree() bool         { return r >= ResourceTree1 && r <= ResourceTree8 }

type AnimalType byte

const (
	AnimalNone          AnimalType = 0
	AnimalRabbit        AnimalType = 1
	AnimalFox           AnimalType = 2
	AnimalStag          AnimalType = 3
	AnimalDeer          AnimalType = 4
	AnimalDuck          AnimalType = 5
	AnimalSheep         AnimalType = 6
	AnimalDeerAlternate AnimalType = 7
	AnimalDuckAlternate AnimalType = 8
	AnimalPackDonkey    AnimalType = 9
)

type OriginalCell struct {
	Texture  TextureType
	Resource ResourceType
	Animal   AnimalType
	Strength byte
}

// MapData is the editable domain model indexed [y][x] in Settlers II odd-r layout.
// Unmodified metadata, textures, objects and extra SWD layers are retained
// losslessly so editing one property cannot destroy unrelated map information.
type MapData struct {
	Width, Height    int
	Heights          [][]byte
	Textures         [][]TextureType
	TextureTriangles [][]TextureTriangles
	Resources        [][]ResourceType
	ResourceAmounts  [][]byte
	Animals          [][]AnimalType
	Starts           []Point

	RawHeader      []byte
	RawLayers      [14][]byte
	Original       [][]OriginalCell
	OriginalStarts []Point
}

func grid[T any](width, height int) [][]T {
	result := make([][]T, height)
	for y := range result {
		result[y] = make([]T, width)
	}
	return result
}

// NewMapData constructs only a logical map without any SWD header or blocks.
func NewMapData(width, height, players int) (*MapData, error) {
	if width < 3 || height < 3 || width > 2048 || height > 2048 {
		return nil, fmt.Errorf("invalid map size %dx%d", width, height)
	}
	if players < 1 || players > 7 {
		return nil, fmt.Errorf("expected 1..7 players")
	}
	m := &MapData{
		Width: width, Height: height,
		Heights: grid[byte](width, height), Textures: grid[TextureType](width, height),
		TextureTriangles: grid[TextureTriangles](width, height), Resources: grid[ResourceType](width, height),
		ResourceAmounts: grid[byte](width, height), Animals: grid[AnimalType](width, height),
		Original: grid[OriginalCell](width, height),
		Starts:   make([]Point, players), OriginalStarts: make([]Point, players),
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			m.Heights[y][x] = 1
			m.Textures[y][x] = TextureMeadow
			m.TextureTriangles[y][x] = TextureTriangles{8, 9}
			m.Original[y][x] = OriginalCell{Texture: TextureMeadow}
		}
	}
	taken := make(map[Point]bool, players)
	for p := 0; p < players; p++ {
		angle := 2 * math.Pi * float64(p) / float64(players)
		x := max(1, min(width-2, int(math.Round(float64(width-1)/2+float64(width)/3*math.Cos(angle)))))
		y := max(1, min(height-2, int(math.Round(float64(height-1)/2+float64(height)/3*math.Sin(angle)))))
		loc := Point{x, y}
		if taken[loc] {
			return nil, fmt.Errorf("map too small for distinct HQ positions")
		}
		taken[loc] = true
		m.Starts[p] = loc
		m.OriginalStarts[p] = Point{-1, -1}
	}
	return m, nil
}

func (m *MapData) InBounds(x, y int) bool {
	return x >= 0 && y >= 0 && x < m.Width && y < m.Height
}

func (m *MapData) InBoundsHex(h Hex) bool {
	p := h.ToOddR()
	return m.InBounds(p.X, p.Y)
}

func (m *MapData) CheckCoordinates(x, y int) error {
	if !m.InBounds(x, y) {
		return fmt.Errorf("coordinate (%d,%d) outside %dx%d map", x, y, m.Width, m.Height)
	}
	return nil
}

func (m *MapData) SetTexture(x, y int, t TextureType) error {
	if err := m.CheckCoordinates(x, y); err != nil {
		return err
	}
	if t == TextureMixed || t == TextureOther {
		return fmt.Errorf("texture %d requires explicit triangle values", t)
	}
	m.Textures[y][x] = t
	if t == TextureWater {
		m.Heights[y][x] = 0
	} else if m.Heights[y][x] == 0 {
		m.Heights[y][x] = 1
	}
	return nil
}

func (m *MapData) SetResource(x, y int, r ResourceType) error {
	if err := m.CheckCoordinates(x, y); err != nil {
		return err
	}
	if r > ResourceTree8 {
		return fmt.Errorf("unknown resource %d", r)
	}
	m.Resources[y][x] = r
	if r.IsOre() {
		m.ResourceAmounts[y][x] = 7
	} else if r.IsSurfaceStone() {
		m.ResourceAmounts[y][x] = byte(r - ResourceSurfaceStone1 + 1)
	}
	return nil
}

// MergeResource applies an odd-sized, centre-anchored mask atomically.
func (m *MapData) MergeResource(r ResourceType, mask [][]bool, origin Point) error {
	if len(mask) == 0 || len(mask)%2 == 0 || len(mask[0]) != len(mask) {
		return fmt.Errorf("resource shape must be an odd square")
	}
	for _, row := range mask {
		if len(row) != len(mask) {
			return fmt.Errorf("ragged resource shape")
		}
	}
	radius := len(mask) / 2
	positions := make([]Point, 0)
	for y, row := range mask {
		for x, on := range row {
			if on {
				positions = append(positions, Point{origin.X + x - radius, origin.Y + y - radius})
			}
		}
	}
	return m.mergeResourcePoints(r, positions)
}

// MergeResourceHex atomically writes a HexMask of resources centred at origin.
func (m *MapData) MergeResourceHex(r ResourceType, mask HexMask, origin Hex) error {
	if mask.Len() == 0 {
		return fmt.Errorf("empty hex resource mask")
	}
	return m.mergeResourcePoints(r, mask.PointsAt(origin))
}

func (m *MapData) mergeResourcePoints(r ResourceType, positions []Point) error {
	if r == ResourceNone || r > ResourceTree8 {
		return fmt.Errorf("invalid resource shape type %d", r)
	}
	for _, pos := range positions {
		if err := m.CheckCoordinates(pos.X, pos.Y); err != nil {
			return err
		}
		if existing := m.Resources[pos.Y][pos.X]; existing != ResourceNone && existing != ResourceUndergroundWater {
			return fmt.Errorf("resource collision at (%d,%d)", pos.X, pos.Y)
		}
		isWater := m.Textures[pos.Y][pos.X] == TextureWater
		if (r == ResourceFish) != isWater {
			return fmt.Errorf("resource %d incompatible with water at (%d,%d)", r, pos.X, pos.Y)
		}
		if r.IsOre() && m.Textures[pos.Y][pos.X] != TextureMountain {
			return fmt.Errorf("mining resource needs mountain at (%d,%d)", pos.X, pos.Y)
		}
		i := pos.Y*m.Width + pos.X
		if m.Animals[pos.Y][pos.X] != AnimalNone || len(m.RawLayers[5]) > i && m.RawLayers[5][i] != 0 {
			return fmt.Errorf("occupied resource tile (%d,%d)", pos.X, pos.Y)
		}
		if r.IsOre() {
			for _, hq := range m.Starts {
				if OddRHexDist(pos, hq) < 4 {
					return fmt.Errorf("mine too close to headquarters (%d,%d)", pos.X, pos.Y)
				}
			}
		}
	}
	for _, pos := range positions {
		if err := m.SetResource(pos.X, pos.Y, r); err != nil {
			return err
		}
	}
	return nil
}
