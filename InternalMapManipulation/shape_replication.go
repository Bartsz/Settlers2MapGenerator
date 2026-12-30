package internalmapmanipulation

import (
	"fmt"
	"math"

	domain "settlers2-final-go/DomainModel"
)

// ReplicateShapes copies sector 0 to all other players.
//   - 2, 3, 4 and 6 players use exact hexagonal lattice automorphisms (lossless
//     cell-by-cell copy, zero rounding or repair).
//   - 5 players rotates masks in physical hex space (CubeRound + frontier repair)
//     and expands mining halos directly from each resolved rotated ore core.
func ReplicateShapes(m *domain.MapData, placements []domain.ShapePlacement, scatter []Hex, players, miningExpansion, innerDiameter int) error {
	if players == 2 || players == 3 || players == 4 || players == 6 {
		return replicateExactHex(m, players)
	}
	if players == 5 {
		return replicateFivePlayerHex(m, placements, scatter, miningExpansion, innerDiameter)
	}
	return fmt.Errorf("unsupported player count %d", players)
}

func replicateExactHex(m *domain.MapData, players int) error {
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			src := Point{X: x, Y: y}
			if !playablePoint(x, y, m.Width, m.Height, players) || ownerOfPoint(src, players, m.Width, m.Height) != 0 {
				continue
			}
			for k := 1; k < players; k++ {
				dest, err := TransformPoint(src, k, players, m.Width, m.Height)
				if err != nil {
					return err
				}
				if !m.InBounds(dest.X, dest.Y) {
					return fmt.Errorf("exact hex transform out of bounds: (%d,%d) -> (%d,%d) player %d", x, y, dest.X, dest.Y, k+1)
				}
				m.Heights[dest.Y][dest.X] = m.Heights[y][x]
				m.Textures[dest.Y][dest.X] = m.Textures[y][x]
				m.TextureTriangles[dest.Y][dest.X] = m.TextureTriangles[y][x]
				m.Resources[dest.Y][dest.X] = m.Resources[y][x]
				m.ResourceAmounts[dest.Y][dest.X] = m.ResourceAmounts[y][x]
				m.Animals[dest.Y][dest.X] = m.Animals[y][x]
			}
		}
	}
	return nil
}

func replicateFivePlayerHex(m *domain.MapData, placements []domain.ShapePlacement, scatter []Hex, miningExpansion, innerDiameter int) error {
	const players = 5
	for player := 1; player < players; player++ {
		reservedCore := make(map[Hex]bool)
		for i, entry := range placements {
			rotatedCenter, err := TransformHex(entry.Center, player, players, m.Width, m.Height)
			if err != nil {
				return err
			}
			if entry.Kind == domain.PlaceMine {
				err = replicateFivePlayerMine(m, entry, rotatedCenter, player, miningExpansion, innerDiameter, reservedCore)
			} else {
				err = replicateFivePlayerShape(m, entry, rotatedCenter, player, innerDiameter, reservedCore)
			}
			if err != nil {
				return fmt.Errorf("player %d shape %d: %w", player+1, i+1, err)
			}
		}
		if err := replicateFivePlayerScatter(m, scatter, player); err != nil {
			return err
		}
	}
	return nil
}

func replicateFivePlayerMine(m *domain.MapData, entry domain.ShapePlacement, rotatedCenter Hex, player, miningExpansion, innerDiameter int, reservedCore map[Hex]bool) error {
	const players = 5
	core, err := resolveRotatedHexMask(m, entry.Mask, entry.Center, player, players, innerDiameter, func(h Hex) bool {
		p := h.ToOddR()
		tex := m.Textures[p.Y][p.X]
		return !reservedCore[h] && (tex == domain.TextureMeadow || tex == domain.TextureMountain) &&
			m.Resources[p.Y][p.X] == domain.ResourceNone && m.Animals[p.Y][p.X] == domain.AnimalNone && !nearAnyHQHex(m, h, 3)
	})
	if err != nil {
		return fmt.Errorf("mine core: %w", err)
	}
	for _, h := range core {
		reservedCore[h] = true
	}
	for _, h := range expandHexes(core, miningExpansion) {
		if !inReplicaFeatureHexArea(m, h, player, players, innerDiameter) || nearAnyHQHex(m, h, 3) {
			continue
		}
		p := h.ToOddR()
		tex := m.Textures[p.Y][p.X]
		if (tex == domain.TextureMeadow || tex == domain.TextureMountain) && m.Animals[p.Y][p.X] == domain.AnimalNone {
			if err := m.SetTexture(p.X, p.Y, domain.TextureMountain); err != nil {
				return err
			}
		}
	}
	for _, h := range core {
		p := h.ToOddR()
		if err := m.SetTexture(p.X, p.Y, domain.TextureMountain); err != nil {
			return err
		}
	}
	if entry.Count == 0 {
		return nil
	}
	prefix, err := rotatedHexPrefix(entry.Mask, core, rotatedCenter, entry.Count, player, players)
	if err != nil {
		return fmt.Errorf("mine variant: %w", err)
	}
	for _, h := range prefix {
		p := h.ToOddR()
		if err := m.SetResource(p.X, p.Y, entry.Resource); err != nil {
			return err
		}
	}
	return nil
}

func replicateFivePlayerShape(m *domain.MapData, entry domain.ShapePlacement, rotatedCenter Hex, player, innerDiameter int, reservedCore map[Hex]bool) error {
	const players = 5
	allowed := func(h Hex) bool {
		if nearAnyHQHex(m, h, 3) {
			return false
		}
		p := h.ToOddR()
		tex, res, anim := m.Textures[p.Y][p.X], m.Resources[p.Y][p.X], m.Animals[p.Y][p.X]
		switch entry.Kind {
		case domain.PlaceLake:
			if tex != domain.TextureMeadow || res != domain.ResourceNone || anim != domain.AnimalNone {
				return false
			}
			for _, d := range domain.HexDirs {
				nh := h.Add(d)
				if ownerOfHex(nh, players, m.Width, m.Height) != player {
					return false
				}
				if np := nh.ToOddR(); m.InBounds(np.X, np.Y) && m.Textures[np.Y][np.X] == domain.TextureWater {
					return false
				}
			}
			return true
		case domain.PlaceStone, domain.PlaceForest, domain.PlaceEmptyMountain:
			return !reservedCore[h] && tex == domain.TextureMeadow && res == domain.ResourceNone && anim == domain.AnimalNone
		case domain.PlaceAnimals:
			return tex == domain.TextureMeadow && anim == domain.AnimalNone && res.IsTree()
		default:
			return false
		}
	}

	hexes, err := resolveRotatedHexMask(m, entry.Mask, entry.Center, player, players, innerDiameter, allowed)
	if err != nil {
		return err
	}
	switch entry.Kind {
	case domain.PlaceLake:
		for _, h := range hexes {
			if p := h.ToOddR(); m.SetTexture(p.X, p.Y, domain.TextureWater) != nil {
				return fmt.Errorf("failed setting water at (%d,%d)", p.X, p.Y)
			}
		}
		for _, h := range rotatedFishHexes(entry.Mask, hexes, rotatedCenter, player, players) {
			p := h.ToOddR()
			if err := m.SetResource(p.X, p.Y, domain.ResourceFish); err != nil {
				return err
			}
			m.ResourceAmounts[p.Y][p.X] = 7
		}
	case domain.PlaceStone:
		for _, h := range hexes {
			reservedCore[h] = true
			p := h.ToOddR()
			if err := m.SetTexture(p.X, p.Y, domain.TextureRocky); err != nil {
				return err
			}
		}
		if entry.Count > 0 {
			active, err := rotatedHexPrefix(entry.Mask, hexes, rotatedCenter, entry.Count, player, players)
			if err != nil {
				return err
			}
			for _, h := range active {
				p := h.ToOddR()
				if err := m.SetResource(p.X, p.Y, domain.ResourceSurfaceStone6); err != nil {
					return err
				}
			}
		}
	case domain.PlaceForest:
		for _, h := range hexes {
			p := h.ToOddR()
			if err := m.SetResource(p.X, p.Y, domain.ResourceTree1+domain.ResourceType((p.X*3+p.Y*11)&7)); err != nil {
				return err
			}
		}
		copyRotatedTreeSpeciesHex(m, entry.Mask, entry.Center, hexes, rotatedCenter, player, players)
	case domain.PlaceAnimals:
		for _, h := range hexes {
			p := h.ToOddR()
			m.Animals[p.Y][p.X] = domain.AnimalRabbit
		}
	case domain.PlaceEmptyMountain:
		for _, h := range hexes {
			p := h.ToOddR()
			if err := m.SetTexture(p.X, p.Y, domain.TextureMountain); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unsupported shape type %d", entry.Kind)
	}
	return nil
}

func replicateFivePlayerScatter(m *domain.MapData, scatter []Hex, player int) error {
	const players = 5
	eligible := func(h Hex) bool {
		if !inReplicaHexArea(m, h, player, players) || nearAnyHQHex(m, h, 3) {
			return false
		}
		p := h.ToOddR()
		return m.Textures[p.Y][p.X] == domain.TextureMeadow && m.Resources[p.Y][p.X] == domain.ResourceNone && m.Animals[p.Y][p.X] == domain.AnimalNone
	}
	for _, srcHex := range scatter {
		dest, err := TransformHex(srcHex, player, players, m.Width, m.Height)
		if err != nil {
			return err
		}
		if !eligible(dest) {
			var found bool
			dest, found = nearestHexInRings(dest, m.Width/2, eligible, nil)
			if !found {
				return fmt.Errorf("player %d: insufficient forest space after hex rotation", player+1)
			}
		}
		sp, dp := srcHex.ToOddR(), dest.ToOddR()
		m.Resources[dp.Y][dp.X] = m.Resources[sp.Y][sp.X]
		m.ResourceAmounts[dp.Y][dp.X] = 1
	}
	return nil
}

func nearAnyHQHex(m *domain.MapData, h Hex, limit int) bool {
	for _, at := range m.Starts {
		if domain.HexDist(h, domain.HexFromPoint(at)) <= limit {
			return true
		}
	}
	return false
}

func inReplicaHexArea(m *domain.MapData, h Hex, k, players int) bool {
	return playableHex(h, m.Width, m.Height, players) && ownerOfHex(h, players, m.Width, m.Height) == k
}

func inReplicaFeatureHexArea(m *domain.MapData, h Hex, k, players, innerDiameter int) bool {
	return inReplicaHexArea(m, h, k, players) && !inInnerNoResourceHex(h, m.Width, m.Height, players, innerDiameter)
}

// nearestHexInRings searches concentric hex rings 1..maxRadius around center
// and returns the first ring's best eligible hex (minimum score if provided,
// otherwise canonical Hex.Less order).
func nearestHexInRings(center Hex, maxRadius int, accept func(Hex) bool, score func(Hex) float64) (Hex, bool) {
	for r := 1; r <= maxRadius; r++ {
		best := math.MaxFloat64
		var winner Hex
		found := false
		for dq := -r; dq <= r; dq++ {
			for dr := -r; dr <= r; dr++ {
				h := center.Add(Hex{Q: dq, R: dr})
				if domain.HexDist(h, center) != r || !accept(h) {
					continue
				}
				sc := 0.0
				if score != nil {
					sc = score(h)
				}
				if !found || sc < best || (sc == best && h.Less(winner)) {
					best, winner, found = sc, h, true
				}
			}
		}
		if found {
			return winner, true
		}
	}
	return Hex{}, false
}

func resolveRotatedHexMask(m *domain.MapData, mask HexMask, from Hex, k, players, innerDiameter int, allowed func(Hex) bool) ([]Hex, error) {
	rotatedCenter, err := TransformHex(from, k, players, m.Width, m.Height)
	if err != nil {
		return nil, err
	}
	rotatedMask, err := RotateHexMask(float64(k)*360.0/float64(players), mask)
	if err != nil {
		return nil, err
	}
	desired := rotatedMask.HexesAt(rotatedCenter)
	valid := func(h Hex) bool { return inReplicaFeatureHexArea(m, h, k, players, innerDiameter) && allowed(h) }

	allValid := len(desired) == mask.Len()
	used := make(map[Hex]bool, len(desired))
	for _, h := range desired {
		if used[h] || !valid(h) {
			allValid = false
			break
		}
		used[h] = true
	}
	if allValid && ConnectedHexes(desired) {
		return desired, nil
	}

	score := func(h Hex) float64 { return hexPhysScore(h, desired) }
	start := rotatedCenter
	if !valid(start) {
		var found bool
		start, found = nearestHexInRings(rotatedCenter, 6, valid, score)
		if !found {
			return nil, fmt.Errorf("rotated hex shape has no valid centre")
		}
	}
	return growConnectedHexes(start, mask.Len(), valid, score, nil)
}

func hexPhysScore(h Hex, desired []Hex) float64 {
	hx, hy := domain.HexToPixel(h)
	best := math.MaxFloat64
	for _, q := range desired {
		qx, qy := domain.HexToPixel(q)
		dx, dy := hx-qx, hy-qy
		if d := dx*dx + dy*dy; d < best {
			best = d
		}
	}
	return best
}

func rotatedHexPrefix(sourceMask HexMask, resolved []Hex, at Hex, count, player, players int) ([]Hex, error) {
	if count < 0 || count > len(resolved) {
		return nil, fmt.Errorf("invalid hex prefix count %d", count)
	}
	if count == 0 {
		return nil, nil
	}
	if count == len(resolved) {
		return resolved, nil
	}
	srcPrefix, err := sourceMask.Prefix(count)
	if err != nil {
		return nil, err
	}
	rotMask, err := RotateHexMask(float64(player)*360.0/float64(players), srcPrefix)
	if err != nil {
		return nil, err
	}
	desired := rotMask.HexesAt(at)
	all := make(map[Hex]bool, len(resolved))
	for _, h := range resolved {
		all[h] = true
	}
	allInside := len(desired) == count
	for _, h := range desired {
		if !all[h] {
			allInside = false
			break
		}
	}
	if allInside && ConnectedHexes(desired) {
		return desired, nil
	}

	score := func(h Hex) float64 { return hexPhysScore(h, desired) }
	seed := resolved[0]
	bestSc, bestDist := math.MaxFloat64, math.MaxInt
	for _, h := range resolved {
		sc, d0 := score(h), domain.HexDist(h, at)
		if sc < bestSc || (sc == bestSc && (d0 < bestDist || (d0 == bestDist && h.Less(seed)))) {
			bestSc, bestDist, seed = sc, d0, h
		}
	}
	return growConnectedHexes(seed, count, func(h Hex) bool { return all[h] }, score, nil)
}

func rotatedFishHexes(sourceMask HexMask, destHexes []Hex, destCenter Hex, player, players int) []Hex {
	trig := symmetryTrig[players][player]
	dcx, dcy := domain.HexToPixel(destCenter)
	used := make(map[Hex]bool, len(destHexes))
	out := make([]Hex, 0, (sourceMask.Len()+3)/4)
	for idx, o := range sourceMask.Offsets {
		if idx%4 != 0 {
			continue
		}
		px, py := domain.HexToPixel(o)
		tx, ty := dcx+px*trig.cos-py*trig.sin, dcy+px*trig.sin+py*trig.cos
		best := math.MaxFloat64
		var winner Hex
		found := false
		for _, dh := range destHexes {
			if used[dh] {
				continue
			}
			dx, dy := domain.HexToPixel(dh)
			if d := (dx-tx)*(dx-tx) + (dy-ty)*(dy-ty); d < best || (d == best && (!found || dh.Less(winner))) {
				best, winner, found = d, dh, true
			}
		}
		if found {
			used[winner] = true
			out = append(out, winner)
		}
	}
	return out
}

func copyRotatedTreeSpeciesHex(m *domain.MapData, sourceMask HexMask, sourceCenter Hex, destHexes []Hex, destCenter Hex, player, players int) {
	srcHexes := sourceMask.HexesAt(sourceCenter)
	srcSpecies := make(map[Hex]domain.ResourceType, len(srcHexes))
	for _, sh := range srcHexes {
		sp := sh.ToOddR()
		if m.InBounds(sp.X, sp.Y) && m.Resources[sp.Y][sp.X].IsTree() {
			srcSpecies[sh] = m.Resources[sp.Y][sp.X]
		}
	}
	if len(srcSpecies) == 0 {
		return
	}
	trig := symmetryTrig[players][player]
	scx, scy := domain.HexToPixel(sourceCenter)
	dcx, dcy := domain.HexToPixel(destCenter)
	for _, dh := range destHexes {
		dp := dh.ToOddR()
		if !m.InBounds(dp.X, dp.Y) || !m.Resources[dp.Y][dp.X].IsTree() {
			continue
		}
		dx, dy := domain.HexToPixel(dh)
		vx, vy := dx-dcx, dy-dcy
		sx, sy := scx+vx*trig.cos+vy*trig.sin, scy-vx*trig.sin+vy*trig.cos
		if r, ok := srcSpecies[domain.PixelToHex(sx, sy)]; ok {
			m.Resources[dp.Y][dp.X] = r
			continue
		}
		best := math.MaxFloat64
		var winner Hex
		var species domain.ResourceType
		found := false
		for _, sh := range srcHexes {
			r, ok := srcSpecies[sh]
			if !ok {
				continue
			}
			shx, shy := domain.HexToPixel(sh)
			if d := (shx-sx)*(shx-sx) + (shy-sy)*(shy-sy); d < best || (d == best && (!found || sh.Less(winner))) {
				best, winner, species, found = d, sh, r, true
			}
		}
		if found {
			m.Resources[dp.Y][dp.X] = species
		}
	}
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
