package internalmapmanipulation

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"

	domain "settlers2-final-go/DomainModel"
)

// UnifiedGenerate runs a linear, domain-first pipeline on the Settlers II
// hexagonal lattice (axial Hex with odd-r SWD storage).
func UnifiedGenerate(req MapRequirements) (Snapshot, error) {
	return unifiedGenerate(req, true)
}

func unifiedGenerate(req MapRequirements, includeSWD bool) (Snapshot, error) {
	if err := req.Validate(); err != nil {
		return Snapshot{}, err
	}
	const attempts = 36
	var last error
	for attempt := 0; attempt < attempts; attempt++ {
		candidate := req
		if attempt > 0 {
			v := rand.New(rand.NewSource(req.Seed))
			for j := 0; j < attempt; j++ {
				candidate.Seed = v.Int63()
			}
		}
		result, err := unifiedGenerateOnce(candidate, includeSWD)
		if err == nil {
			return result, nil
		}
		last = err
	}
	return Snapshot{}, fmt.Errorf("could not place map features after %d attempts: %w", attempts, last)
}

type genContext struct {
	req         MapRequirements
	m           *domain.MapData
	width       int
	height      int
	rng         *rand.Rand
	protectedHQ []Hex
	reserved    map[Hex]bool
	placements  []domain.ShapePlacement
	scattered   []Hex
	descriptors []compactDescriptor
}

func unifiedGenerateOnce(req MapRequirements, includeSWD bool) (Snapshot, error) {
	if err := req.Validate(); err != nil {
		return Snapshot{}, err
	}
	width, height := domain.MapDimensions(req.PlayableDiameter, req.MapSymmetry)
	m, err := NewMapData(width, height, req.EffectiveHQCount())
	if err != nil {
		return Snapshot{}, err
	}
	center := domain.MapCenterHex(width, height)
	outerMountainLimit := domain.CircularRadius(width, height) + domain.CircularMountainBorderWidth
	outerMountainLimitSq := outerMountainLimit * outerMountainLimit
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			m.Heights[y][x] = byte(req.LandLevel)
			if !playablePoint(x, y, width, height, req.MapSymmetry) {
				if domain.HexRadiusSq(domain.HexFromOddR(x, y), center) <= outerMountainLimitSq {
					m.Textures[y][x] = domain.TextureMountain
				} else {
					m.Textures[y][x] = domain.TextureSnow
				}
			}
		}
	}

	g := &genContext{
		req:      req,
		m:        m,
		width:    width,
		height:   height,
		rng:      rand.New(rand.NewSource(req.Seed)),
		reserved: make(map[Hex]bool),
	}
	if err := g.placeHeadquarters(); err != nil {
		return Snapshot{}, err
	}
	for _, step := range []func() error{
		g.placeLakes,
		g.placeDeposits,
		g.placeEmptyMountains,
		g.placeForests,
		g.placeWildlife,
	} {
		if err := step(); err != nil {
			return Snapshot{}, err
		}
	}
	if err := ReplicateShapes(g.m, g.placements, g.scattered, req.MapSymmetry, req.MiningTerrainExpansion, g.effectiveInnerDiameter()); err != nil {
		return Snapshot{}, err
	}
	return g.finalize(includeSWD)
}

func (g *genContext) effectiveInnerDiameter() int {
	if !domain.IsCircularSymmetry(g.req.MapSymmetry) || g.req.InnerNoResourceDiameter <= 0 {
		return 0
	}
	return g.req.InnerNoResourceDiameter
}

func (g *genContext) inInnerExcluded(h Hex) bool {
	return inInnerNoResourceHex(h, g.width, g.height, g.req.MapSymmetry, g.effectiveInnerDiameter())
}

func (g *genContext) available(h Hex) bool {
	if g.inInnerExcluded(h) {
		return false
	}
	return g.availableForScatter(h)
}

func (g *genContext) nearProtectedHQ(h Hex, limit int) bool {
	for _, at := range g.protectedHQ {
		if domain.HexDist(h, at) <= limit {
			return true
		}
	}
	return false
}

func (g *genContext) availableForScatter(h Hex) bool {
	if !playableHex(h, g.width, g.height, g.req.MapSymmetry) || !inMasterSectorHex(h, g.req.MapSymmetry, g.width, g.height) || g.nearProtectedHQ(h, 3) || g.reserved[h] {
		return false
	}
	p := h.ToOddR()
	return g.m.Textures[p.Y][p.X] == domain.TextureMeadow && g.m.Resources[p.Y][p.X] == domain.ResourceNone && g.m.Animals[p.Y][p.X] == domain.AnimalNone
}

func (g *genContext) placeHeadquarters() error {
	origin := chooseOriginHex(g.req, g.width, g.height, g.rng)
	g.protectedHQ = make([]Hex, g.req.MapSymmetry)
	for k := 0; k < g.req.MapSymmetry; k++ {
		hqHex, err := TransformHex(origin, k, g.req.MapSymmetry, g.width, g.height)
		if err != nil {
			return err
		}
		g.protectedHQ[k] = hqHex
	}
	hqCount := g.req.EffectiveHQCount()
	step := 1
	if g.req.MapSymmetry == 6 {
		step = 6 / hqCount
	}
	g.m.Starts = make([]Point, hqCount)
	for i := 0; i < hqCount; i++ {
		g.m.Starts[i] = g.protectedHQ[i*step].ToOddR()
	}
	return nil
}

func (g *genContext) placeLakes() error {
	lakeN, lakeSize := g.req.LakeRequirements.ResourceRegionsPerUser, g.req.LakeRequirements.MinTilesPerRegion
	for j := 0; j < lakeN; j++ {
		mask, err := GenerateHexMask(lakeSize, g.rng.Int63())
		if err != nil {
			return err
		}
		at, err := g.choosePlacement(mask, func(h Hex) bool {
			if !g.available(h) {
				return false
			}
			for _, d := range domain.HexDirs {
				nh := h.Add(d)
				if !inMasterSectorHex(nh, g.req.MapSymmetry, g.width, g.height) {
					return false
				}
				if np := nh.ToOddR(); g.m.InBounds(np.X, np.Y) && g.m.Textures[np.Y][np.X] == domain.TextureWater {
					return false
				}
			}
			return true
		}, nil)
		if err != nil {
			return fmt.Errorf("lake %d: %w", j+1, err)
		}
		if err := EmbedLakeHex(g.m, mask, at); err != nil {
			return err
		}
		g.placements = append(g.placements, domain.ShapePlacement{Mask: mask, Center: at, Kind: domain.PlaceLake, Count: lakeSize})
		for idx, h := range mask.HexesAt(at) {
			if idx%4 == 0 {
				p := h.ToOddR()
				if err := g.m.SetResource(p.X, p.Y, domain.ResourceFish); err != nil {
					return err
				}
				g.m.ResourceAmounts[p.Y][p.X] = 7
			}
		}
	}
	return nil
}

func (g *genContext) placeDeposits() error {
	oreTypes := []domain.ResourceType{domain.ResourceCoal, domain.ResourceIron, domain.ResourceGold, domain.ResourceGranite}
	rules := []ResourceRequirements{g.req.CoalRequirements, g.req.IronRequirements, g.req.GoldRequirements, g.req.GraniteRequirements, g.req.SurfaceStoneRequirements}
	for kind, rule := range rules {
		isStone := kind == 4
		for j, count := range clusterSizes(rule.TilesPerUser, rule.ResourceRegionsPerUser) {
			mask, err := GenerateHexMask(count, g.rng.Int63())
			if err != nil {
				return err
			}
			footprint := mask
			if !isStone {
				footprint, err = MineralTerrainHexMask(mask, g.req.MiningTerrainExpansion)
				if err != nil {
					return err
				}
			}
			at, err := g.chooseDepositLocation(mask, footprint, isStone)
			if err != nil {
				return fmt.Errorf("resource %d, cluster %d: %w", kind+1, j+1, err)
			}
			desc, err := g.resolveVariantDescriptor(kind, count, at)
			if err != nil {
				return err
			}
			tex := domain.TextureMountain
			if isStone {
				tex = domain.TextureRocky
			}
			if err := EmbedTextureHex(g.m, footprint, at, tex); err != nil {
				return err
			}
			if desc.Count > 0 {
				active, err := mask.Prefix(desc.Count)
				if err != nil {
					return err
				}
				if isStone {
					err = EmbedSurfaceStonesHex(g.m, active, at)
				} else {
					err = EmbedResourceHex(g.m, active, at, oreTypes[desc.Type])
				}
				if err != nil {
					return fmt.Errorf("deposit %d: %w", len(g.descriptors)+1, err)
				}
			}
			for _, h := range mask.HexesAt(at) {
				g.reserved[h] = true
			}
			pKind, res := domain.PlaceMine, domain.ResourceSurfaceStone6
			if isStone {
				pKind = domain.PlaceStone
			} else {
				res = oreTypes[desc.Type]
			}
			g.placements = append(g.placements, domain.ShapePlacement{Mask: mask, TerrainMask: footprint, Center: at, Kind: pKind, Resource: res, Count: desc.Count})
			g.descriptors = append(g.descriptors, desc)
		}
	}
	if len(g.req.Variant) > 0 && len(g.req.Variant) != len(g.descriptors) {
		return fmt.Errorf("variant length does not match clusters (%d vs %d)", len(g.req.Variant), len(g.descriptors))
	}
	return nil
}

func (g *genContext) chooseDepositLocation(mask, footprint HexMask, isStone bool) (Hex, error) {
	if isStone {
		return g.choosePlacement(footprint, g.available, nil)
	}
	return g.choosePlacement(footprint, func(h Hex) bool {
		if !playableHex(h, g.width, g.height, g.req.MapSymmetry) || !inMasterSectorHex(h, g.req.MapSymmetry, g.width, g.height) || g.inInnerExcluded(h) || g.nearProtectedHQ(h, 3) {
			return false
		}
		p := h.ToOddR()
		tex := g.m.Textures[p.Y][p.X]
		return (tex == domain.TextureMeadow || tex == domain.TextureMountain) && g.m.Animals[p.Y][p.X] == domain.AnimalNone
	}, func(at Hex) bool {
		for _, h := range mask.HexesAt(at) {
			p := h.ToOddR()
			if g.m.Resources[p.Y][p.X] != domain.ResourceNone || g.reserved[h] {
				return false
			}
		}
		return true
	})
}

func (g *genContext) resolveVariantDescriptor(kind, capacity int, at Hex) (compactDescriptor, error) {
	atPt := at.ToOddR()
	desc := compactDescriptor{Type: kind, Capacity: capacity, Count: capacity, Center: []int{atPt.X, atPt.Y}}
	if len(g.req.Variant) == 0 {
		return desc, nil
	}
	idx := len(g.descriptors)
	if idx >= len(g.req.Variant) {
		return desc, fmt.Errorf("variant has %d regions, expected at least %d", len(g.req.Variant), idx+1)
	}
	desc.Count = g.req.Variant[idx]
	desc.Type = g.req.VariantTypes[idx]
	if desc.Count > desc.Capacity {
		return desc, fmt.Errorf("variant %d exceeds capacity", idx+1)
	}
	if (kind == 4) != (desc.Type == 4) {
		return desc, fmt.Errorf("surface stones cannot become underground minerals")
	}
	return desc, nil
}

func (g *genContext) placeEmptyMountains() error {
	rule := g.req.EmptyMountainRequirements
	for j, count := range clusterSizes(rule.TilesPerUser, rule.ResourceRegionsPerUser) {
		mask, err := GenerateHexMask(count, g.rng.Int63())
		if err != nil {
			return err
		}
		at, err := g.choosePlacement(mask, g.available, nil)
		if err != nil {
			return fmt.Errorf("empty mountain cluster %d: %w", j+1, err)
		}
		if err := EmbedTextureHex(g.m, mask, at, domain.TextureMountain); err != nil {
			return err
		}
		g.placements = append(g.placements, domain.ShapePlacement{Mask: mask, Center: at, Kind: domain.PlaceEmptyMountain})
	}
	return nil
}

func (g *genContext) placeForests() error {
	rule := g.req.ForestRequirements
	for j, count := range clusterSizes(rule.TilesPerUser, rule.ResourceRegionsPerUser) {
		mask, err := GenerateHexMask(count, g.rng.Int63())
		if err != nil {
			return err
		}
		at, err := g.choosePlacement(mask, g.available, nil)
		if err != nil {
			return fmt.Errorf("forest %d: %w", j+1, err)
		}
		g.placements = append(g.placements, domain.ShapePlacement{Mask: mask, Center: at, Kind: domain.PlaceForest, Count: count})
		if err := EmbedForestHex(g.m, mask, at); err != nil {
			return err
		}
	}
	for y := 0; y < g.height; y++ {
		for x := 0; x < g.width; x++ {
			h := domain.HexFromOddR(x, y)
			if g.availableForScatter(h) && g.rng.Intn(100) < g.req.WoodsFillInRate {
				g.scattered = append(g.scattered, h)
				g.m.Resources[y][x] = domain.ResourceTree1 + domain.ResourceType(g.rng.Intn(8))
				g.m.ResourceAmounts[y][x] = 1
			}
		}
	}
	return nil
}

func (g *genContext) placeWildlife() error {
	rule := g.req.AnimalRequirements
	sizes := clusterSizes(rule.TilesPerUser, rule.ResourceRegionsPerUser)
	if len(sizes) == 0 {
		return nil
	}
	forestCells := make(map[Hex]bool)
	for _, entry := range g.placements {
		if entry.Kind == domain.PlaceForest {
			for _, h := range entry.Mask.HexesAt(entry.Center) {
				forestCells[h] = true
			}
		}
	}
	if len(forestCells) == 0 {
		return fmt.Errorf("wildlife requires at least one generated forest cluster")
	}
	centres := make([]Hex, 0, len(forestCells))
	for y := 0; y < g.height; y++ {
		for x := 0; x < g.width; x++ {
			h := domain.HexFromOddR(x, y)
			if forestCells[h] && inMasterSectorHex(h, g.req.MapSymmetry, g.width, g.height) && g.m.Resources[y][x].IsTree() {
				centres = append(centres, h)
			}
		}
	}
	for j, count := range sizes {
		mask, err := GenerateHexMask(count, g.rng.Int63())
		if err != nil {
			return err
		}
		g.rng.Shuffle(len(centres), func(a, b int) { centres[a], centres[b] = centres[b], centres[a] })
		at, ok := g.findAnimalSite(mask, forestCells, centres)
		if !ok {
			return fmt.Errorf("wildlife %d: insufficient connected forest area for a %d-animal cluster", j+1, count)
		}
		g.placements = append(g.placements, domain.ShapePlacement{Mask: mask, Center: at, Kind: domain.PlaceAnimals, Count: count})
		if err := EmbedAnimalsHex(g.m, mask, at); err != nil {
			return err
		}
	}
	return nil
}

func (g *genContext) findAnimalSite(mask HexMask, forestCells map[Hex]bool, centres []Hex) (Hex, bool) {
	for _, at := range centres {
		valid := true
		for _, h := range mask.HexesAt(at) {
			p := h.ToOddR()
			if !g.m.InBounds(p.X, p.Y) || !forestCells[h] || !playableHex(h, g.width, g.height, g.req.MapSymmetry) ||
				g.inInnerExcluded(h) || !inMasterSectorHex(h, g.req.MapSymmetry, g.width, g.height) || g.m.Animals[p.Y][p.X] != domain.AnimalNone ||
				!g.m.Resources[p.Y][p.X].IsTree() || g.nearProtectedHQ(h, 3) {
				valid = false
				break
			}
		}
		if valid {
			return at, true
		}
	}
	return Hex{}, false
}

func (g *genContext) finalize(includeSWD bool) (Snapshot, error) {
	lakeN, lakeSize := g.req.LakeRequirements.ResourceRegionsPerUser, g.req.LakeRequirements.MinTilesPerRegion
	stats, err := collectDomainStats(g.m, g.req.MapSymmetry, lakeN, lakeSize)
	if err != nil {
		return Snapshot{}, err
	}
	if err := validateParity(stats); err != nil {
		return Snapshot{}, err
	}
	if err := validateInnerNoResourceZone(g.m, g.req.MapSymmetry, g.effectiveInnerDiameter()); err != nil {
		return Snapshot{}, err
	}
	for _, p := range g.m.Starts {
		if !g.m.InBounds(p.X, p.Y) || g.m.Textures[p.Y][p.X] != domain.TextureMeadow || g.m.Resources[p.Y][p.X] != domain.ResourceNone || g.m.Animals[p.Y][p.X] != domain.AnimalNone {
			return Snapshot{}, fmt.Errorf("HQ at %d,%d obstructed", p.X, p.Y)
		}
	}
	if !includeSWD {
		raw, err := json.Marshal(makeDomainPreview(g.m, stats, g.descriptors, g.req))
		return Snapshot{Preview: raw}, err
	}

	RaiseMiningAreas(g.m, g.req.MapSymmetry, g.req.LandLevel)
	RaiseOuterMountains(g.m, g.req.MapSymmetry, g.req.LandLevel, g.req.Seed)
	native, err := ToSWD(g.m)
	if err != nil {
		return Snapshot{}, fmt.Errorf("export SWD: %w", err)
	}
	if err := validateSWDDimensions(native, g.width, g.height); err != nil {
		return Snapshot{}, err
	}
	final, err := MapDataFromSWD(native)
	if err != nil {
		return Snapshot{}, err
	}
	actual, err := collectDomainStats(final, g.req.MapSymmetry, lakeN, lakeSize)
	if err != nil {
		return Snapshot{}, err
	}
	if err := validateParity(actual); err != nil {
		return Snapshot{}, err
	}
	if err := validateInnerNoResourceZone(final, g.req.MapSymmetry, g.effectiveInnerDiameter()); err != nil {
		return Snapshot{}, err
	}
	if err := validateStartingPositionsFromBytes(native, len(g.m.Starts)); err != nil {
		return Snapshot{}, err
	}
	raw, err := json.Marshal(makeDomainPreview(final, actual, g.descriptors, g.req))
	return Snapshot{Preview: raw, SWD: native}, err
}

func (g *genContext) choosePlacement(mask HexMask, allowed func(Hex) bool, accept func(Hex) bool) (Hex, error) {
	center := domain.MapCenterHex(g.width, g.height)
	cpx, cpy := domain.HexToPixel(center)
	maxRadius := float64(domain.CircularRadius(g.width, g.height))
	totalCells := g.width * g.height

	for trial := 0; trial < 300+totalCells; trial++ {
		var h Hex
		if trial < 300 {
			if g.req.MapSymmetry == 2 || g.req.MapSymmetry == 4 {
				startX, startY := g.width/2, 0
				if g.req.MapSymmetry == 4 {
					startY = g.height/2 + 1
				}
				h = domain.HexFromOddR(startX+g.rng.Intn(g.width-startX), startY+g.rng.Intn(g.height-startY))
			} else {
				minR := math.Max(maxRadius*.10, float64(g.effectiveInnerDiameter())/2.0)
				maxR := maxRadius * .94
				if maxR < minR {
					maxR = maxRadius
				}
				radius := minR + g.rng.Float64()*math.Max(0, maxR-minR)
				angle := (g.rng.Float64()*2 - 1) * .92 * math.Pi / float64(g.req.MapSymmetry)
				h = domain.PixelToHex(cpx+radius*math.Cos(angle), cpy+radius*math.Sin(angle))
			}
		} else {
			i := trial - 300
			h = domain.HexFromOddR(i%g.width, i/g.width)
		}
		if g.canPlaceMask(h, mask, allowed) && (accept == nil || accept(h)) {
			return h, nil
		}
	}
	return Hex{}, fmt.Errorf("no room for a connected %d-tile hex shape; reduce the number of clusters or resources", mask.Len())
}

func (g *genContext) canPlaceMask(at Hex, mask HexMask, allowed func(Hex) bool) bool {
	for _, o := range mask.Offsets {
		pos := at.Add(o)
		if !allowed(pos) {
			return false
		}
		if g.req.MapSymmetry != 5 {
			continue
		}
		for player := 1; player < 5; player++ {
			t, err := TransformHex(pos, player, 5, g.width, g.height)
			if err != nil || !playableHex(t, g.width, g.height, 5) || g.inInnerExcluded(t) || ownerOfHex(t, 5, g.width, g.height) != player {
				return false
			}
		}
	}
	return true
}

func clusterSizes(total, groups int) []int {
	if total <= 0 || groups <= 0 {
		return nil
	}
	out := make([]int, groups)
	base, rem := total/groups, total%groups
	for i := range out {
		out[i] = base
		if i < rem {
			out[i]++
		}
	}
	return out
}

func chooseOriginHex(req MapRequirements, width, height int, rng *rand.Rand) Hex {
	round := req.MapSymmetry != 2 && req.MapSymmetry != 4
	center := domain.MapCenterHex(width, height)
	cpx, cpy := domain.HexToPixel(center)
	maxRadius := float64(domain.CircularRadius(width, height))

	for attempt := 0; attempt < 5000; attempt++ {
		var h Hex
		if round {
			radius := maxRadius * float64(req.StartRadiusPercent) / 100
			angle := (rng.Float64()*2 - 1) * .20 * math.Pi / float64(req.MapSymmetry)
			h = domain.PixelToHex(cpx+radius*math.Cos(angle), cpy+radius*math.Sin(angle))
		} else {
			margin := 5
			minX, maxX := width/2+margin, width-margin
			minY, maxY := margin, height-margin
			if req.MapSymmetry == 4 {
				minY = height/2 + margin
			}
			if maxX <= minX || maxY <= minY {
				continue
			}
			h = domain.HexFromOddR(minX+rng.Intn(maxX-minX), minY+rng.Intn(maxY-minY))
		}
		if validOriginHex(h, req.MapSymmetry, width, height) {
			return h
		}
	}
	if req.MapSymmetry == 4 {
		return domain.HexFromOddR(width*3/4, height*3/4)
	}
	if req.MapSymmetry == 2 {
		return domain.HexFromOddR(width*3/4, height/2)
	}
	return domain.PixelToHex(cpx+maxRadius*0.55, cpy)
}

func validOriginHex(origin Hex, players, width, height int) bool {
	hqs := make([]Hex, players)
	for k := 0; k < players; k++ {
		q, err := TransformHex(origin, k, players, width, height)
		if err != nil {
			return false
		}
		qp := q.ToOddR()
		if qp.X < 4 || qp.Y < 4 || qp.X >= width-4 || qp.Y >= height-4 || !playableHex(q, width, height, players) || ownerOfHex(q, players, width, height) != k {
			return false
		}
		for dq := -3; dq <= 3; dq++ {
			for dr := -3; dr <= 3; dr++ {
				cand := q.Add(Hex{Q: dq, R: dr})
				if domain.HexDist(cand, q) <= 3 && !playableHex(cand, width, height, players) {
					return false
				}
			}
		}
		hqs[k] = q
	}
	for k := 1; k < players; k++ {
		if domain.HexDist(hqs[0], hqs[k]) < 4 {
			return false
		}
	}
	return true
}

func makeDomainPreview(m *domain.MapData, stats symmetryStats, clusters []compactDescriptor, req MapRequirements) map[string]any {
	tiles := make([]int, m.Width*m.Height)
	deposits := make([]int, len(tiles))
	hq := make([][]int, len(m.Starts))
	for k, p := range m.Starts {
		hq[k] = []int{p.X, p.Y}
	}
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			i := y*m.Width + x
			r := m.Resources[y][x]
			switch m.Textures[y][x] {
			case domain.TextureWater:
				tiles[i] = 5
			case domain.TextureMountain:
				tiles[i] = 4
			case domain.TextureRocky:
				tiles[i] = 6
			case domain.TextureSnow:
				tiles[i] = 7
			default:
				if r.IsTree() {
					tiles[i] = 2
					if m.Animals[y][x] != domain.AnimalNone {
						tiles[i] = 3
					}
				}
			}
			switch {
			case r == domain.ResourceCoal:
				deposits[i] = 1
			case r == domain.ResourceIron:
				deposits[i] = 2
			case r == domain.ResourceGold:
				deposits[i] = 3
			case r == domain.ResourceGranite:
				deposits[i] = 4
			case r.IsSurfaceStone():
				deposits[i] = 5
			case r == domain.ResourceFish:
				deposits[i] = 6
			case m.Animals[y][x] != domain.AnimalNone:
				deposits[i] = 7
			}
		}
	}
	innerDiameter := 0
	if domain.IsCircularSymmetry(req.MapSymmetry) && req.InnerNoResourceDiameter > 0 {
		innerDiameter = req.InnerNoResourceDiameter
	}
	report := map[string]any{"perPlayer": req.LakeRequirements.ResourceRegionsPerUser, "tilesPerLake": req.LakeRequirements.MinTilesPerRegion, "totalWaterPerPlayer": req.LakeRequirements.TilesPerUser, "fishPerPlayer": stats.Fish[0], "method": "native-hex-grid"}
	return map[string]any{"width": m.Width, "height": m.Height, "tiles": tiles, "deposits": deposits, "hq": hq, "hqCount": len(m.Starts), "harbors": [][]int{}, "clusters": clusters, "symmetryReport": stats, "lakesReport": report, "innerNoResourceDiameter": innerDiameter, "circleRatio": 1.0, "issues": []string{}, "architecture": "domain-hex-odd-r-swd"}
}

func validateInnerNoResourceZone(m *domain.MapData, players, innerDiameter int) error {
	if !domain.IsCircularSymmetry(players) || innerDiameter <= 0 {
		return nil
	}
	center := domain.MapCenterHex(m.Width, m.Height)
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			h := domain.HexFromOddR(x, y)
			if !domain.InInnerNoResourceCircle(h, center, innerDiameter) {
				continue
			}
			if m.Textures[y][x] != domain.TextureMeadow {
				return fmt.Errorf("disallowed terrain %d inside inner no-resource circle at (%d,%d)", m.Textures[y][x], x, y)
			}
			r := m.Resources[y][x]
			if r != domain.ResourceNone && r != domain.ResourceUndergroundWater && !r.IsTree() {
				return fmt.Errorf("disallowed resource %d inside inner no-resource circle at (%d,%d)", r, x, y)
			}
			if m.Animals[y][x] != domain.AnimalNone {
				return fmt.Errorf("disallowed wildlife %d inside inner no-resource circle at (%d,%d)", m.Animals[y][x], x, y)
			}
		}
	}
	return nil
}
