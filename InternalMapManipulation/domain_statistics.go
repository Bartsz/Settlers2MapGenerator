package internalmapmanipulation

import (
	"fmt"

	domain "settlers2-final-go/DomainModel"
)

func collectDomainStats(m *domain.MapData, players, lakeCount, lakeSize int) (symmetryStats, error) {
	stats := symmetryStats{Players: players, TemplateSource: 0}
	makeArr := func() []int { return make([]int, players) }
	stats.Water = makeArr()
	stats.Coal = makeArr()
	stats.Iron = makeArr()
	stats.Gold = makeArr()
	stats.Granite = makeArr()
	stats.Rocks = makeArr()
	stats.Forests = makeArr()
	stats.Fish = makeArr()
	stats.Animals = makeArr()
	stats.Lakes = makeArr()
	sectorArea := makeArr()

	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			if !playablePoint(x, y, m.Width, m.Height, players) {
				continue
			}
			k := ownerOfPoint(Point{X: x, Y: y}, players, m.Width, m.Height)
			if k < 0 {
				// Single central hex (3/5/6p) or neutral meadow mirror seam (4p).
				if m.Textures[y][x] == domain.TextureWater || m.Resources[y][x] != domain.ResourceNone || m.Animals[y][x] != domain.AnimalNone {
					return stats, fmt.Errorf("feature on neutral boundary at (%d,%d)", x, y)
				}
				continue
			}
			if k >= players {
				return stats, fmt.Errorf("bad sector %d for (%d,%d)", k, x, y)
			}
			sectorArea[k]++
			switch m.Resources[y][x] {
			case domain.ResourceCoal:
				stats.Coal[k]++
			case domain.ResourceIron:
				stats.Iron[k]++
			case domain.ResourceGold:
				stats.Gold[k]++
			case domain.ResourceGranite:
				stats.Granite[k]++
			case domain.ResourceFish:
				stats.Fish[k]++
			}
			if m.Resources[y][x] >= domain.ResourceTree1 && m.Resources[y][x] <= domain.ResourceTree8 {
				stats.Forests[k]++
			}
			if m.Resources[y][x] >= domain.ResourceSurfaceStone1 && m.Resources[y][x] <= domain.ResourceSurfaceStone6 {
				stats.Rocks[k]++
			}
			if m.Textures[y][x] == domain.TextureWater {
				stats.Water[k]++
			}
			if m.Animals[y][x] != domain.AnimalNone {
				stats.Animals[k]++
			}
		}
	}
	stats.PlayablePerPlayer = sectorArea[0]

	// Inspect actual connected water bodies using true Settlers II odd-r hex
	// neighbours so rasterization or seam contacts can never merge/split lakes.
	visited := make([]bool, m.Width*m.Height)
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			at := y*m.Width + x
			if visited[at] || m.Textures[y][x] != domain.TextureWater {
				continue
			}
			if !playablePoint(x, y, m.Width, m.Height, players) {
				return stats, fmt.Errorf("lake outside playable map")
			}
			owner := ownerOfPoint(Point{X: x, Y: y}, players, m.Width, m.Height)
			if owner < 0 {
				return stats, fmt.Errorf("lake on neutral boundary at (%d,%d)", x, y)
			}
			visited[at] = true
			queue := []Point{{X: x, Y: y}}
			for head := 0; head < len(queue); head++ {
				p := queue[head]
				for _, np := range domain.OddRNeighbors(p) {
					if np.X < 0 || np.Y < 0 || np.X >= m.Width || np.Y >= m.Height {
						continue
					}
					idx := np.Y*m.Width + np.X
					if visited[idx] || m.Textures[np.Y][np.X] != domain.TextureWater {
						continue
					}
					if ownerOfPoint(np, players, m.Width, m.Height) != owner {
						return stats, fmt.Errorf("lake crosses player sectors")
					}
					visited[idx] = true
					queue = append(queue, np)
				}
			}
			stats.Lakes[owner]++
			if len(queue) != lakeSize {
				return stats, fmt.Errorf("player %d: lake has %d tiles instead of %d", owner+1, len(queue), lakeSize)
			}
		}
	}
	for player, count := range stats.Lakes {
		if count != lakeCount {
			return stats, fmt.Errorf("player %d has %d lakes instead of %d", player+1, count, lakeCount)
		}
	}
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			if m.Resources[y][x] == domain.ResourceFish && m.Textures[y][x] != domain.TextureWater {
				return stats, fmt.Errorf("fish outside lake at %d,%d", x, y)
			}
		}
	}
	return stats, nil
}

func validateParity(stats symmetryStats) error {
	for _, series := range []struct {
		name   string
		values []int
	}{{"lake water", stats.Water}, {"coal", stats.Coal}, {"iron", stats.Iron}, {"gold", stats.Gold}, {"granite", stats.Granite}, {"fish", stats.Fish}, {"animals", stats.Animals}, {"surface stones", stats.Rocks}, {"forest", stats.Forests}, {"lakes", stats.Lakes}} {
		for k, v := range series.values {
			if v != series.values[0] {
				return fmt.Errorf("resource imbalance %s player %d: %d instead of %d", series.name, k+1, v, series.values[0])
			}
		}
	}
	return nil
}
