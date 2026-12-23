package internalmapmanipulation

import (
	"fmt"

	domain "settlers2-final-go/DomainModel"
)

func collectDomainStats(m *domain.MapData, players, lakeCount, lakeSize int) (symmetryStats, error) {
	stats := symmetryStats{
		Players: players, TemplateSource: 0,
		Water: make([]int, players), Coal: make([]int, players), Iron: make([]int, players),
		Gold: make([]int, players), Granite: make([]int, players), Rocks: make([]int, players),
		Forests: make([]int, players), Fish: make([]int, players), Animals: make([]int, players),
		Lakes: make([]int, players),
	}
	sectorArea := make([]int, players)

	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			if !playablePoint(x, y, m.Width, m.Height, players) {
				continue
			}
			k := ownerOfPoint(Point{X: x, Y: y}, players, m.Width, m.Height)
			if k < 0 {
				if m.Textures[y][x] == domain.TextureWater || m.Resources[y][x] != domain.ResourceNone || m.Animals[y][x] != domain.AnimalNone {
					return stats, fmt.Errorf("feature on neutral boundary at (%d,%d)", x, y)
				}
				continue
			}
			if k >= players {
				return stats, fmt.Errorf("bad sector %d for (%d,%d)", k, x, y)
			}
			sectorArea[k]++
			r := m.Resources[y][x]
			switch {
			case r == domain.ResourceCoal:
				stats.Coal[k]++
			case r == domain.ResourceIron:
				stats.Iron[k]++
			case r == domain.ResourceGold:
				stats.Gold[k]++
			case r == domain.ResourceGranite:
				stats.Granite[k]++
			case r == domain.ResourceFish:
				stats.Fish[k]++
			case r.IsTree():
				stats.Forests[k]++
			case r.IsSurfaceStone():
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

	if err := countConnectedLakes(m, players, lakeCount, lakeSize, stats.Lakes); err != nil {
		return stats, err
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

func countConnectedLakes(m *domain.MapData, players, lakeCount, lakeSize int, counts []int) error {
	visited := make([]bool, m.Width*m.Height)
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			at := y*m.Width + x
			if visited[at] || m.Textures[y][x] != domain.TextureWater {
				continue
			}
			if !playablePoint(x, y, m.Width, m.Height, players) {
				return fmt.Errorf("lake outside playable map")
			}
			owner := ownerOfPoint(Point{X: x, Y: y}, players, m.Width, m.Height)
			if owner < 0 {
				return fmt.Errorf("lake on neutral boundary at (%d,%d)", x, y)
			}
			visited[at] = true
			queue := []Point{{X: x, Y: y}}
			for head := 0; head < len(queue); head++ {
				for _, np := range domain.OddRNeighbors(queue[head]) {
					if !m.InBounds(np.X, np.Y) {
						continue
					}
					idx := np.Y*m.Width + np.X
					if visited[idx] || m.Textures[np.Y][np.X] != domain.TextureWater {
						continue
					}
					if ownerOfPoint(np, players, m.Width, m.Height) != owner {
						return fmt.Errorf("lake crosses player sectors")
					}
					visited[idx] = true
					queue = append(queue, np)
				}
			}
			counts[owner]++
			if len(queue) != lakeSize {
				return fmt.Errorf("player %d: lake has %d tiles instead of %d", owner+1, len(queue), lakeSize)
			}
		}
	}
	for player, count := range counts {
		if count != lakeCount {
			return fmt.Errorf("player %d has %d lakes instead of %d", player+1, count, lakeCount)
		}
	}
	return nil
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
