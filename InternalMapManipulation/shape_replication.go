package internalmapmanipulation

import (
	"fmt"
	"math"

	domain "settlers2-final-go/DomainModel"
)

// ReplicateShapes copies sector 0 to all other players.
//   - 2, 3, 4 and 6 players have exact hexagonal lattice automorphisms (180°,
//     120°, odd-r reflections, 60°), so every cell of sector 0 is copied
//     losslessly cell-by-cell with zero rounding, zero holes and zero repair.
//   - 5 players has no 5-fold hex lattice automorphism; it rotates masks in
//     physical hex space (CubeRound + connected frontier repair) and expands
//     mining mountain halos directly from each resolved rotated ore core.
func ReplicateShapes(m *domain.MapData, placements []domain.ShapePlacement, scatter []Hex, players, miningExpansion int) error {
	if players == 2 || players == 3 || players == 4 || players == 6 {
		return replicateExactHex(m, players)
	}
	if players == 5 {
		return replicateFivePlayerHex(m, placements, scatter, miningExpansion)
	}
	return fmt.Errorf("unsupported player count %d", players)
}

func replicateExactHex(m *domain.MapData, players int) error {
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			if !playablePoint(x, y, m.Width, m.Height, players) {
				continue
			}
			src := Point{X: x, Y: y}
			if ownerOfPoint(src, players, m.Width, m.Height) != 0 {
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

func replicateFivePlayerHex(m *domain.MapData, placements []domain.ShapePlacement, scatter []Hex, miningExpansion int) error {
	const players = 5
	for player := 1; player < players; player++ {
		reservedCore := make(map[Hex]bool)
		for i, entry := range placements {
			rotatedCenter, err := TransformHex(entry.Center, player, players, m.Width, m.Height)
			if err != nil {
				return err
			}
			if entry.Kind == domain.PlaceMine {
				// Resolve full-capacity core first (variant-independent), then
				// expand its mountain halo directly from the resolved core so
				// no gap can open between ore and mountain terrain.
				core, err := resolveRotatedHexMask(m, entry.Mask, entry.Center, player, players, func(h Hex) bool {
					p := h.ToOddR()
					return !reservedCore[h] &&
						(m.Textures[p.Y][p.X] == domain.TextureMeadow || m.Textures[p.Y][p.X] == domain.TextureMountain) &&
						m.Resources[p.Y][p.X] == domain.ResourceNone &&
						m.Animals[p.Y][p.X] == domain.AnimalNone &&
						!nearAnyHQHex(m, h, 3)
				})
				if err != nil {
					return fmt.Errorf("player %d mine %d core: %w", player+1, i+1, err)
				}
				for _, h := range core {
					reservedCore[h] = true
				}
				halo := expandHexSlice(core, miningExpansion)
				for _, h := range halo {
					if !inReplicaHexArea(m, h, player, players) || nearAnyHQHex(m, h, 3) {
						continue
					}
					p := h.ToOddR()
					if (m.Textures[p.Y][p.X] == domain.TextureMeadow || m.Textures[p.Y][p.X] == domain.TextureMountain) && m.Animals[p.Y][p.X] == domain.AnimalNone {
						if err := m.SetTexture(p.X, p.Y, domain.TextureMountain); err != nil {
							return err
						}
					}
				}
				// Ensure all core cells are mountain even if expansion == 0.
				for _, h := range core {
					p := h.ToOddR()
					if err := m.SetTexture(p.X, p.Y, domain.TextureMountain); err != nil {
						return err
					}
				}
				if entry.Count == 0 {
					continue
				}
				prefix, err := rotatedHexPrefix(entry.Mask, core, rotatedCenter, entry.Count, player, players)
				if err != nil {
					return fmt.Errorf("player %d mine %d variant: %w", player+1, i+1, err)
				}
				for _, h := range prefix {
					p := h.ToOddR()
					if err := m.SetResource(p.X, p.Y, entry.Resource); err != nil {
						return err
					}
				}
				continue
			}

			allowed := func(h Hex) bool {
				if nearAnyHQHex(m, h, 3) {
					return false
				}
				p := h.ToOddR()
				switch entry.Kind {
				case domain.PlaceLake:
					if m.Textures[p.Y][p.X] != domain.TextureMeadow || m.Resources[p.Y][p.X] != domain.ResourceNone || m.Animals[p.Y][p.X] != domain.AnimalNone {
						return false
					}
					for _, d := range domain.HexDirs {
						nh := h.Add(d)
						if ownerOfHex(nh, players, m.Width, m.Height) != player {
							return false
						}
						np := nh.ToOddR()
						if m.InBounds(np.X, np.Y) && m.Textures[np.Y][np.X] == domain.TextureWater {
							return false
						}
					}
					return true
				case domain.PlaceStone, domain.PlaceForest, domain.PlaceEmptyMountain:
					return !reservedCore[h] && m.Textures[p.Y][p.X] == domain.TextureMeadow && m.Resources[p.Y][p.X] == domain.ResourceNone && m.Animals[p.Y][p.X] == domain.AnimalNone
				case domain.PlaceAnimals:
					r := m.Resources[p.Y][p.X]
					return m.Textures[p.Y][p.X] == domain.TextureMeadow && m.Animals[p.Y][p.X] == domain.AnimalNone && r >= domain.ResourceTree1 && r <= domain.ResourceTree8
				}
				return false
			}

			hexes, err := resolveRotatedHexMask(m, entry.Mask, entry.Center, player, players, allowed)
			if err != nil {
				return fmt.Errorf("player %d shape %d: %w", player+1, i+1, err)
			}
			switch entry.Kind {
			case domain.PlaceLake:
				for _, h := range hexes {
					p := h.ToOddR()
					if err := m.SetTexture(p.X, p.Y, domain.TextureWater); err != nil {
						return err
					}
				}
				fishHexes := rotatedFishHexes(entry.Mask, entry.Center, hexes, rotatedCenter, player, players)
				for _, h := range fishHexes {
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
		}

		for _, srcHex := range scatter {
			dest, err := TransformHex(srcHex, player, players, m.Width, m.Height)
			if err != nil {
				return err
			}
			if !eligibleScatterHex(m, dest, player, players) {
				found := false
				for radius := 1; radius <= m.Width/2 && !found; radius++ {
					for dq := -radius; dq <= radius && !found; dq++ {
						for dr := -radius; dr <= radius; dr++ {
							cand := dest.Add(Hex{Q: dq, R: dr})
							if domain.HexDist(cand, dest) != radius {
								continue
							}
							if eligibleScatterHex(m, cand, player, players) {
								dest = cand
								found = true
								break
							}
						}
					}
				}
				if !found {
					return fmt.Errorf("player %d: insufficient forest space after hex rotation", player+1)
				}
			}
			sp := srcHex.ToOddR()
			dp := dest.ToOddR()
			m.Resources[dp.Y][dp.X] = m.Resources[sp.Y][sp.X]
			m.ResourceAmounts[dp.Y][dp.X] = 1
		}
	}
	return nil
}

func expandHexSlice(base []Hex, rings int) []Hex {
	out := make([]Hex, 0, len(base)*(1+rings))
	seen := make(map[Hex]bool, len(base)*2)
	frontier := make([]Hex, 0, len(base))
	for _, h := range base {
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
			frontier = append(frontier, h)
		}
	}
	for r := 0; r < rings; r++ {
		next := make([]Hex, 0, len(frontier)*2)
		for _, h := range frontier {
			for _, d := range domain.HexDirs {
				nh := h.Add(d)
				if !seen[nh] {
					seen[nh] = true
					out = append(out, nh)
					next = append(next, nh)
				}
			}
		}
		frontier = next
	}
	return out
}

func nearAnyHQHex(m *domain.MapData, h Hex, limit int) bool {
	for _, at := range m.Starts {
		if domain.HexDist(h, domain.HexFromPoint(at)) <= limit {
			return true
		}
	}
	return false
}

func eligibleScatterHex(m *domain.MapData, h Hex, player, players int) bool {
	if !inReplicaHexArea(m, h, player, players) || nearAnyHQHex(m, h, 3) {
		return false
	}
	p := h.ToOddR()
	return m.Textures[p.Y][p.X] == domain.TextureMeadow && m.Resources[p.Y][p.X] == domain.ResourceNone && m.Animals[p.Y][p.X] == domain.AnimalNone
}

func inReplicaHexArea(m *domain.MapData, h Hex, k, players int) bool {
	return playableHex(h, m.Width, m.Height, players) && ownerOfHex(h, players, m.Width, m.Height) == k
}

func resolveRotatedHexMask(m *domain.MapData, mask HexMask, from Hex, k, players int, allowed func(Hex) bool) ([]Hex, error) {
	rotatedCenter, err := TransformHex(from, k, players, m.Width, m.Height)
	if err != nil {
		return nil, err
	}
	degrees := float64(k) * 360.0 / float64(players)
	rotatedMask, err := RotateHexMask(degrees, mask)
	if err != nil {
		return nil, err
	}
	desired := rotatedMask.HexesAt(rotatedCenter)
	allValid := true
	used := make(map[Hex]bool, len(desired))
	for _, h := range desired {
		if used[h] || !inReplicaHexArea(m, h, k, players) || !allowed(h) {
			allValid = false
		}
		used[h] = true
	}
	if len(desired) != mask.Len() {
		return nil, fmt.Errorf("rotated hex mask cardinality changed: %d -> %d", mask.Len(), len(desired))
	}
	if allValid && ConnectedHexes(desired) {
		return desired, nil
	}

	valid := func(h Hex) bool { return inReplicaHexArea(m, h, k, players) && allowed(h) }
	start := rotatedCenter
	if !valid(start) {
		best := math.MaxFloat64
		found := false
		for r := 1; r <= 6; r++ {
			for dq := -r; dq <= r; dq++ {
				for dr := -r; dr <= r; dr++ {
					h := rotatedCenter.Add(Hex{Q: dq, R: dr})
					if domain.HexDist(h, rotatedCenter) != r || !valid(h) {
						continue
					}
					sc := hexPhysScore(h, desired)
					if sc < best || (sc == best && (!found || h.R < start.R || (h.R == start.R && h.Q < start.Q))) {
						best = sc
						start = h
						found = true
					}
				}
			}
			if found {
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("rotated hex shape has no valid centre")
		}
	}
	result := []Hex{start}
	placed := map[Hex]bool{start: true}
	for len(result) < mask.Len() {
		best := math.MaxFloat64
		var winner Hex
		found := false
		for _, base := range result {
			for _, d := range domain.HexDirs {
				h := base.Add(d)
				if placed[h] || !valid(h) {
					continue
				}
				sc := hexPhysScore(h, desired)
				if sc < best || (sc == best && (!found || h.R < winner.R || (h.R == winner.R && h.Q < winner.Q))) {
					winner = h
					best = sc
					found = true
				}
			}
		}
		if !found {
			return nil, fmt.Errorf("cannot retain %d-cell connected hex shape after rotation (%d placed)", mask.Len(), len(result))
		}
		result = append(result, winner)
		placed[winner] = true
	}
	return result, nil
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
	if allInside {
		for _, h := range desired {
			if !all[h] {
				allInside = false
				break
			}
		}
	}
	if allInside && ConnectedHexes(desired) {
		return desired, nil
	}
	seed := resolved[0]
	bestSc := math.MaxFloat64
	bestDist := math.MaxInt
	for _, h := range resolved {
		sc := hexPhysScore(h, desired)
		d0 := domain.HexDist(h, at)
		if sc < bestSc || (sc == bestSc && (d0 < bestDist || (d0 == bestDist && (h.R < seed.R || (h.R == seed.R && h.Q < seed.Q))))) {
			bestSc, bestDist, seed = sc, d0, h
		}
	}
	result := []Hex{seed}
	placed := map[Hex]bool{seed: true}
	for len(result) < count {
		best := math.MaxFloat64
		var winner Hex
		found := false
		for _, base := range result {
			for _, d := range domain.HexDirs {
				h := base.Add(d)
				if !all[h] || placed[h] {
					continue
				}
				sc := hexPhysScore(h, desired)
				if sc < best || (sc == best && (!found || h.R < winner.R || (h.R == winner.R && h.Q < winner.Q))) {
					best, winner, found = sc, h, true
				}
			}
		}
		if !found {
			return nil, fmt.Errorf("could not preserve connected hex prefix of %d cells", count)
		}
		result = append(result, winner)
		placed[winner] = true
	}
	return result, nil
}

func rotatedFishHexes(sourceMask HexMask, sourceCenter Hex, destHexes []Hex, destCenter Hex, player, players int) []Hex {
	trig := symmetryTrig[players][player]
	dcx, dcy := domain.HexToPixel(destCenter)
	used := make(map[Hex]bool, len(destHexes))
	out := make([]Hex, 0, (sourceMask.Len()+3)/4)
	for idx, o := range sourceMask.Offsets {
		if idx%4 != 0 {
			continue
		}
		px, py := domain.HexToPixel(o)
		tx := dcx + px*trig.cos - py*trig.sin
		ty := dcy + px*trig.sin + py*trig.cos
		best := math.MaxFloat64
		var winner Hex
		found := false
		for _, dh := range destHexes {
			if used[dh] {
				continue
			}
			dx, dy := domain.HexToPixel(dh)
			ddx, ddy := dx-tx, dy-ty
			if d := ddx*ddx + ddy*ddy; d < best || (d == best && (!found || dh.R < winner.R || (dh.R == winner.R && dh.Q < winner.Q))) {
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
		if m.InBounds(sp.X, sp.Y) && m.Resources[sp.Y][sp.X] >= domain.ResourceTree1 && m.Resources[sp.Y][sp.X] <= domain.ResourceTree8 {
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
		if !m.InBounds(dp.X, dp.Y) || m.Resources[dp.Y][dp.X] < domain.ResourceTree1 || m.Resources[dp.Y][dp.X] > domain.ResourceTree8 {
			continue
		}
		dx, dy := domain.HexToPixel(dh)
		vx, vy := dx-dcx, dy-dcy
		sx := scx + vx*trig.cos + vy*trig.sin
		sy := scy - vx*trig.sin + vy*trig.cos
		rounded := domain.PixelToHex(sx, sy)
		if r, ok := srcSpecies[rounded]; ok {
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
			ddx, ddy := shx-sx, shy-sy
			if d := ddx*ddx + ddy*ddy; d < best || (d == best && (!found || sh.R < winner.R || (sh.R == winner.R && sh.Q < winner.Q))) {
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
