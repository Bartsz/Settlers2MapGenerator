package internalmapmanipulation

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"

	domain "settlers2-final-go/DomainModel"
)

// UnifiedGenerate is a linear, domain-first pipeline running natively on the
// Settlers II hexagonal lattice (axial Hex with odd-r SWD storage).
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

func unifiedGenerateOnce(req MapRequirements, includeSWD bool) (Snapshot, error) {
	if err := req.Validate(); err != nil {
		return Snapshot{}, err
	}
	width, height := domain.MapDimensions(req.PlayableDiameter, req.MapSymmetry)
	m, err := NewMapData(width, height, req.MapSymmetry)
	if err != nil {
		return Snapshot{}, err
	}
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			m.Heights[y][x] = byte(req.LandLevel)
			if !playablePoint(x, y, m.Width, m.Height, req.MapSymmetry) {
				m.Textures[y][x] = domain.TextureMountain
			}
		}
	}
	rng := rand.New(rand.NewSource(req.Seed))
	origin := chooseOriginHex(req, width, height, rng)
	m.Starts = make([]Point, req.MapSymmetry)
	for k := 0; k < req.MapSymmetry; k++ {
		hqHex, e := TransformHex(origin, k, req.MapSymmetry, width, height)
		if e != nil {
			return Snapshot{}, e
		}
		m.Starts[k] = hqHex.ToOddR()
	}

	// Capacity reservations are independent of the active mineral variant.
	reserved := make(map[Hex]bool)
	available := func(h Hex, preferTrees bool) bool {
		if !playableHex(h, width, height, req.MapSymmetry) || !inMasterSectorHex(h, req.MapSymmetry, width, height) || nearAnyHQHex(m, h, 3) {
			return false
		}
		p := h.ToOddR()
		if m.Textures[p.Y][p.X] != domain.TextureMeadow || m.Animals[p.Y][p.X] != domain.AnimalNone {
			return false
		}
		if reserved[h] {
			return false
		}
		r := m.Resources[p.Y][p.X]
		if preferTrees {
			return r >= domain.ResourceTree1 && r <= domain.ResourceTree8
		}
		return r == domain.ResourceNone
	}

	placements := make([]domain.ShapePlacement, 0)
	scatteredTrees := make([]Hex, 0)
	var descriptors []compactDescriptor

	// 1. Lakes first: keep 1-hex buffer inside sector 0 so replicated lakes
	// cannot touch or merge across sector boundaries.
	lakeN, lakeSize := req.LakeRequirements.ResourceRegionsPerUser, req.LakeRequirements.MinTilesPerRegion
	for j := 0; j < lakeN; j++ {
		mask, e := GenerateHexMask(lakeSize, rng.Int63())
		if e != nil {
			return Snapshot{}, e
		}
		at, e := choosePlacementHex(req, width, height, rng, mask, func(h Hex) bool {
			if !available(h, false) {
				return false
			}
			for _, d := range domain.HexDirs {
				nh := h.Add(d)
				if !inMasterSectorHex(nh, req.MapSymmetry, width, height) {
					return false
				}
				np := nh.ToOddR()
				if m.InBounds(np.X, np.Y) && m.Textures[np.Y][np.X] == domain.TextureWater {
					return false
				}
			}
			return true
		})
		if e != nil {
			return Snapshot{}, fmt.Errorf("lake %d: %w", j+1, e)
		}
		if err := EmbedLakeHex(m, mask, at); err != nil {
			return Snapshot{}, err
		}
		placements = append(placements, domain.ShapePlacement{Mask: mask, Center: at, Kind: domain.PlaceLake, Count: lakeSize})
		for idx, h := range mask.HexesAt(at) {
			if idx%4 == 0 {
				p := h.ToOddR()
				if e := m.SetResource(p.X, p.Y, domain.ResourceFish); e != nil {
					return Snapshot{}, e
				}
				m.ResourceAmounts[p.Y][p.X] = 7
			}
		}
	}

	// 2. Four underground mineral families + surface stones share GenerateHexMask.
	types := []domain.ResourceType{domain.ResourceCoal, domain.ResourceIron, domain.ResourceGold, domain.ResourceGranite}
	requirements := []ResourceRequirements{req.CoalRequirements, req.IronRequirements, req.GoldRequirements, req.GraniteRequirements, req.SurfaceStoneRequirements}
	for kind, rule := range requirements {
		if rule.TilesPerUser == 0 {
			continue
		}
		for j := 0; j < rule.ResourceRegionsPerUser; j++ {
			count := rule.TilesPerUser / rule.ResourceRegionsPerUser
			if j < rule.TilesPerUser%rule.ResourceRegionsPerUser {
				count++
			}
			mask, e := GenerateHexMask(count, rng.Int63())
			if e != nil {
				return Snapshot{}, e
			}
			footprint := mask
			if kind != 4 {
				footprint, e = MineralTerrainHexMask(mask, req.MiningTerrainExpansion)
				if e != nil {
					return Snapshot{}, e
				}
			}
			var at Hex
			if kind != 4 {
				at, e = choosePlacementHex(req, width, height, rng, footprint, func(h Hex) bool {
					if !playableHex(h, width, height, req.MapSymmetry) || !inMasterSectorHex(h, req.MapSymmetry, width, height) || nearAnyHQHex(m, h, 3) {
						return false
					}
					p := h.ToOddR()
					return (m.Textures[p.Y][p.X] == domain.TextureMeadow || m.Textures[p.Y][p.X] == domain.TextureMountain) &&
						m.Animals[p.Y][p.X] == domain.AnimalNone
				}, placementChoiceHex{accept: func(at Hex) bool {
					for _, h := range mask.HexesAt(at) {
						p := h.ToOddR()
						if m.Resources[p.Y][p.X] != domain.ResourceNone || reserved[h] {
							return false
						}
					}
					return true
				}})
			} else {
				at, e = choosePlacementHex(req, width, height, rng, footprint, func(h Hex) bool {
					return available(h, false)
				})
			}
			if e != nil {
				return Snapshot{}, fmt.Errorf("resource %d, cluster %d: %w", kind+1, j+1, e)
			}
			atPt := at.ToOddR()
			desc := compactDescriptor{Type: kind, Capacity: count, Count: count, Center: []int{atPt.X, atPt.Y}}
			variantIndex := len(descriptors)
			if len(req.Variant) > 0 {
				if variantIndex >= len(req.Variant) {
					return Snapshot{}, fmt.Errorf("variant has %d regions, expected at least %d", len(req.Variant), variantIndex+1)
				}
				desc.Count = req.Variant[variantIndex]
				desc.Type = req.VariantTypes[variantIndex]
				if desc.Count > desc.Capacity {
					return Snapshot{}, fmt.Errorf("variant %d exceeds capacity", variantIndex+1)
				}
				if (kind == 4) != (desc.Type == 4) {
					return Snapshot{}, fmt.Errorf("surface stones cannot become underground minerals")
				}
			}
			if kind != 4 {
				if e := EmbedTextureHex(m, footprint, at, domain.TextureMountain); e != nil {
					return Snapshot{}, e
				}
			} else {
				if e := EmbedTextureHex(m, footprint, at, domain.TextureRocky); e != nil {
					return Snapshot{}, e
				}
			}
			if desc.Count > 0 {
				active, e := ConnectedHexPrefix(mask, desc.Count)
				if e != nil {
					return Snapshot{}, e
				}
				if kind == 4 {
					e = EmbedSurfaceStonesHex(m, active, at)
				} else {
					e = EmbedResourceHex(m, active, at, types[desc.Type])
				}
				if e != nil {
					return Snapshot{}, fmt.Errorf("deposit %d: %w", variantIndex+1, e)
				}
			}
			placementKind := domain.PlaceMine
			resource := types[0]
			if kind == 4 {
				placementKind = domain.PlaceStone
				resource = domain.ResourceSurfaceStone6
			} else {
				resource = types[desc.Type]
			}
			for _, h := range mask.HexesAt(at) {
				reserved[h] = true
			}
			placements = append(placements, domain.ShapePlacement{Mask: mask, TerrainMask: footprint, Center: at, Kind: placementKind, Resource: resource, Count: desc.Count})
			descriptors = append(descriptors, desc)
		}
	}
	if len(req.Variant) > 0 && len(req.Variant) != len(descriptors) {
		return Snapshot{}, fmt.Errorf("variant length does not match clusters (%d vs %d)", len(req.Variant), len(descriptors))
	}

	// Empty mining hills without ore.
	if rule := req.EmptyMountainRequirements; rule.TilesPerUser > 0 {
		for j := 0; j < rule.ResourceRegionsPerUser; j++ {
			count := rule.TilesPerUser / rule.ResourceRegionsPerUser
			if j < rule.TilesPerUser%rule.ResourceRegionsPerUser {
				count++
			}
			mask, e := GenerateHexMask(count, rng.Int63())
			if e != nil {
				return Snapshot{}, e
			}
			at, e := choosePlacementHex(req, width, height, rng, mask, func(h Hex) bool { return available(h, false) })
			if e != nil {
				return Snapshot{}, fmt.Errorf("empty mountain cluster %d: %w", j+1, e)
			}
			if e := EmbedTextureHex(m, mask, at, domain.TextureMountain); e != nil {
				return Snapshot{}, e
			}
			placements = append(placements, domain.ShapePlacement{Mask: mask, Center: at, Kind: domain.PlaceEmptyMountain})
		}
	}

	// 3. Grouped forests, then scatter fill on unoccupied meadow in sector 0.
	if rule := req.ForestRequirements; rule.TilesPerUser > 0 {
		for j := 0; j < rule.ResourceRegionsPerUser; j++ {
			count := rule.TilesPerUser / rule.ResourceRegionsPerUser
			if j < rule.TilesPerUser%rule.ResourceRegionsPerUser {
				count++
			}
			mask, e := GenerateHexMask(count, rng.Int63())
			if e != nil {
				return Snapshot{}, e
			}
			at, e := choosePlacementHex(req, width, height, rng, mask, func(h Hex) bool { return available(h, false) })
			if e != nil {
				return Snapshot{}, fmt.Errorf("forest %d: %w", j+1, e)
			}
			placements = append(placements, domain.ShapePlacement{Mask: mask, Center: at, Kind: domain.PlaceForest, Count: count})
			if e := EmbedForestHex(m, mask, at); e != nil {
				return Snapshot{}, e
			}
		}
	}
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			h := domain.HexFromOddR(x, y)
			if available(h, false) && rng.Intn(100) < req.WoodsFillInRate {
				scatteredTrees = append(scatteredTrees, h)
				m.Resources[y][x] = domain.ResourceTree1 + domain.ResourceType(rng.Intn(8))
				m.ResourceAmounts[y][x] = 1
			}
		}
	}

	// 4. Wildlife strictly inside contiguous grouped forest clusters.
	if rule := req.AnimalRequirements; rule.TilesPerUser > 0 {
		for j := 0; j < rule.ResourceRegionsPerUser; j++ {
			count := rule.TilesPerUser / rule.ResourceRegionsPerUser
			if j < rule.TilesPerUser%rule.ResourceRegionsPerUser {
				count++
			}
			mask, e := GenerateHexMask(count, rng.Int63())
			if e != nil {
				return Snapshot{}, e
			}
			at, e := chooseAnimalPlacementHex(req, width, height, rng, mask, m, placements)
			if e != nil {
				return Snapshot{}, fmt.Errorf("wildlife %d: %w", j+1, e)
			}
			placements = append(placements, domain.ShapePlacement{Mask: mask, Center: at, Kind: domain.PlaceAnimals, Count: count})
			if e := EmbedAnimalsHex(m, mask, at); e != nil {
				return Snapshot{}, e
			}
		}
	}

	// 5. Replicate sector 0 to all other players on the hex lattice.
	if err := ReplicateShapes(m, placements, scatteredTrees, req.MapSymmetry, req.MiningTerrainExpansion); err != nil {
		return Snapshot{}, err
	}

	// 6. Validate quantifiable balance parity before height/SWD passes.
	stats, e := collectDomainStats(m, req.MapSymmetry, lakeN, lakeSize)
	if e != nil {
		return Snapshot{}, e
	}
	if e := validateParity(stats); e != nil {
		return Snapshot{}, e
	}
	for _, p := range m.Starts {
		if !m.InBounds(p.X, p.Y) || m.Textures[p.Y][p.X] != domain.TextureMeadow || m.Resources[p.Y][p.X] != domain.ResourceNone || m.Animals[p.Y][p.X] != domain.AnimalNone {
			return Snapshot{}, fmt.Errorf("HQ at %d,%d obstructed", p.X, p.Y)
		}
	}
	if !includeSWD {
		raw, e := json.Marshal(makeDomainPreview(m, stats, descriptors, req))
		if e != nil {
			return Snapshot{}, e
		}
		return Snapshot{Preview: raw}, nil
	}

	// 7. Heights and SWD export.
	RaiseMiningAreas(m, req.MapSymmetry, req.LandLevel)
	RaiseOuterMountains(m, req.MapSymmetry, req.LandLevel, req.Seed)
	native, err := ToSWD(m)
	if err != nil {
		return Snapshot{}, fmt.Errorf("export SWD: %w", err)
	}
	if err := validateSWDDimensions(native, width, height); err != nil {
		return Snapshot{}, err
	}
	final, e := MapDataFromSWD(native)
	if e != nil {
		return Snapshot{}, e
	}
	actual, e := collectDomainStats(final, req.MapSymmetry, lakeN, lakeSize)
	if e != nil {
		return Snapshot{}, e
	}
	if e := validateParity(actual); e != nil {
		return Snapshot{}, e
	}
	if e := validateStartingPositionsFromBytes(native, req.MapSymmetry); e != nil {
		return Snapshot{}, e
	}
	preview := makeDomainPreview(final, actual, descriptors, req)
	raw, e := json.Marshal(preview)
	if e != nil {
		return Snapshot{}, e
	}
	return Snapshot{Preview: raw, SWD: native}, nil
}

func chooseOriginHex(req MapRequirements, width, height int, rng *rand.Rand) Hex {
	round := req.MapSymmetry != 2 && req.MapSymmetry != 4
	center := domain.MapCenterHex(width, height)
	cpx, cpy := domain.HexToPixel(center)
	maxRadius := float64(domain.CircularRadius(width))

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
			p := Point{X: minX + rng.Intn(maxX-minX), Y: minY + rng.Intn(maxY-minY)}
			h = domain.HexFromPoint(p)
		}
		valid := true
		hqs := make([]Hex, req.MapSymmetry)
		for k := 0; k < req.MapSymmetry; k++ {
			q, err := TransformHex(h, k, req.MapSymmetry, width, height)
			if err != nil {
				valid = false
				break
			}
			qp := q.ToOddR()
			if qp.X < 4 || qp.Y < 4 || qp.X >= width-4 || qp.Y >= height-4 || !playableHex(q, width, height, req.MapSymmetry) || ownerOfHex(q, req.MapSymmetry, width, height) != k {
				valid = false
				break
			}
			// Keep the immediate 3-hex HQ clear zone inside playable land.
			for dq := -3; dq <= 3 && valid; dq++ {
				for dr := -3; dr <= 3; dr++ {
					cand := q.Add(Hex{Q: dq, R: dr})
					if domain.HexDist(cand, q) <= 3 && !playableHex(cand, width, height, req.MapSymmetry) {
						valid = false
						break
					}
				}
			}
			hqs[k] = q
		}
		if valid {
			for k := 1; k < req.MapSymmetry; k++ {
				if domain.HexDist(hqs[0], hqs[k]) < 4 {
					valid = false
					break
				}
			}
		}
		if valid {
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

type placementChoiceHex struct {
	accept func(Hex) bool
	score  func(Hex) int
}

func choosePlacementHex(req MapRequirements, width, height int, rng *rand.Rand, mask HexMask, allowed func(Hex) bool, option ...placementChoiceHex) (Hex, error) {
	center := domain.MapCenterHex(width, height)
	cpx, cpy := domain.HexToPixel(center)
	maxRadius := float64(domain.CircularRadius(width))
	totalCells := width * height
	best, bestScore, haveBest := Hex{}, -1, false

	for trial := 0; trial < 300+totalCells; trial++ {
		var h Hex
		if trial < 300 {
			if req.MapSymmetry == 2 || req.MapSymmetry == 4 {
				startX, startY := width/2, 0
				if req.MapSymmetry == 4 {
					startY = height/2 + 1
				}
				p := Point{X: startX + rng.Intn(width-startX), Y: startY + rng.Intn(height-startY)}
				h = domain.HexFromPoint(p)
			} else {
				radius := maxRadius * (.10 + rng.Float64()*.84)
				angle := (rng.Float64()*2 - 1) * .92 * math.Pi / float64(req.MapSymmetry)
				h = domain.PixelToHex(cpx+radius*math.Cos(angle), cpy+radius*math.Sin(angle))
			}
		} else {
			if trial == 300 && haveBest {
				return best, nil
			}
			i := trial - 300
			h = domain.HexFromOddR(i%width, i/width)
		}

		valid := true
		for _, o := range mask.Offsets {
			pos := h.Add(o)
			if !allowed(pos) {
				valid = false
				break
			}
			// Exact hex modes (2/3/4/6) automatically preserve playability and
			// sector ownership across all copies; 5p checks rotated targets.
			if req.MapSymmetry == 5 {
				for player := 1; player < req.MapSymmetry; player++ {
					at, e := TransformHex(pos, player, req.MapSymmetry, width, height)
					if e != nil || !playableHex(at, width, height, req.MapSymmetry) || ownerOfHex(at, req.MapSymmetry, width, height) != player {
						valid = false
						break
					}
				}
				if !valid {
					break
				}
			}
		}
		if valid && (len(option) == 0 || option[0].accept == nil || option[0].accept(h)) {
			if len(option) == 0 || option[0].score == nil {
				return h, nil
			}
			score := option[0].score(h)
			if !haveBest || score > bestScore {
				best, bestScore, haveBest = h, score, true
			}
		}
	}
	if haveBest {
		return best, nil
	}
	return Hex{}, fmt.Errorf("no room for a connected %d-tile hex shape; reduce the number of clusters or resources", mask.Len())
}

func validateStartingPositionsFromBytes(data []byte, players int) error {
	s, err := parseSwd(data)
	if err != nil {
		return err
	}
	return validateStartingPositions(s, players)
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
			default:
				if r >= domain.ResourceTree1 && r <= domain.ResourceTree8 {
					tiles[i] = 2
					if m.Animals[y][x] != domain.AnimalNone {
						tiles[i] = 3
					}
				}
			}
			switch r {
			case domain.ResourceCoal:
				deposits[i] = 1
			case domain.ResourceIron:
				deposits[i] = 2
			case domain.ResourceGold:
				deposits[i] = 3
			case domain.ResourceGranite:
				deposits[i] = 4
			case domain.ResourceFish:
				deposits[i] = 6
			default:
				if r >= domain.ResourceSurfaceStone1 && r <= domain.ResourceSurfaceStone6 {
					deposits[i] = 5
				} else if m.Animals[y][x] != domain.AnimalNone {
					deposits[i] = 7
				}
			}
		}
	}
	report := map[string]any{"perPlayer": req.LakeRequirements.ResourceRegionsPerUser, "tilesPerLake": req.LakeRequirements.MinTilesPerRegion, "totalWaterPerPlayer": req.LakeRequirements.TilesPerUser, "fishPerPlayer": stats.Fish[0], "method": "native-hex-grid"}
	return map[string]any{"width": m.Width, "height": m.Height, "tiles": tiles, "deposits": deposits, "hq": hq, "harbors": [][]int{}, "clusters": clusters, "symmetryReport": stats, "lakesReport": report, "circleRatio": 1.0, "issues": []string{}, "architecture": "domain-hex-odd-r-swd"}
}

func chooseAnimalPlacementHex(req MapRequirements, width, height int, rng *rand.Rand, mask HexMask, m *domain.MapData, placements []domain.ShapePlacement) (Hex, error) {
	centres := make([]Hex, 0)
	forestCells := make(map[Hex]bool)
	for _, entry := range placements {
		if entry.Kind != domain.PlaceForest {
			continue
		}
		for _, h := range entry.Mask.HexesAt(entry.Center) {
			forestCells[h] = true
		}
	}
	if len(forestCells) == 0 {
		return Hex{}, fmt.Errorf("wildlife requires at least one generated forest cluster")
	}
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			h := domain.HexFromOddR(x, y)
			if forestCells[h] && inMasterSectorHex(h, req.MapSymmetry, width, height) && m.Resources[y][x] >= domain.ResourceTree1 && m.Resources[y][x] <= domain.ResourceTree8 {
				centres = append(centres, h)
			}
		}
	}
	rng.Shuffle(len(centres), func(i, j int) { centres[i], centres[j] = centres[j], centres[i] })
	for _, at := range centres {
		valid := true
		for _, h := range mask.HexesAt(at) {
			p := h.ToOddR()
			if !m.InBounds(p.X, p.Y) || !forestCells[h] || !playableHex(h, width, height, req.MapSymmetry) || !inMasterSectorHex(h, req.MapSymmetry, width, height) || m.Animals[p.Y][p.X] != domain.AnimalNone || m.Resources[p.Y][p.X] < domain.ResourceTree1 || m.Resources[p.Y][p.X] > domain.ResourceTree8 || nearAnyHQHex(m, h, 3) {
				valid = false
				break
			}
		}
		if valid {
			return at, nil
		}
	}
	return Hex{}, fmt.Errorf("insufficient connected forest area for a %d-animal cluster; increase forest coverage or reduce wildlife", mask.Len())
}
