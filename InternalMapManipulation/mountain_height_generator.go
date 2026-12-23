package internalmapmanipulation

import (
	"math"

	domain "settlers2-final-go/DomainModel"
)

// RaiseMiningAreas is applied after sector replication using true odd-r hex
// neighbourhood. Every connected mountain patch within the playable area has a
// two-cell inward transition: boundary=land+2, next=land+4, core=land+5.
func RaiseMiningAreas(m *domain.MapData, players, landLevel int) {
	distances := make([][]int, m.Height)
	queue := make([]Point, 0, m.Width*m.Height)
	for y := 0; y < m.Height; y++ {
		distances[y] = make([]int, m.Width)
		for x := 0; x < m.Width; x++ {
			if !playablePoint(x, y, m.Width, m.Height, players) || m.Textures[y][x] != domain.TextureMountain {
				distances[y][x] = -1
				continue
			}
			boundary := false
			for _, np := range domain.OddRNeighbors(Point{X: x, Y: y}) {
				if np.X < 0 || np.Y < 0 || np.X >= m.Width || np.Y >= m.Height || m.Textures[np.Y][np.X] != domain.TextureMountain || !playablePoint(np.X, np.Y, m.Width, m.Height, players) {
					boundary = true
					break
				}
			}
			if boundary {
				distances[y][x] = 0
				queue = append(queue, Point{X: x, Y: y})
			} else {
				distances[y][x] = -2
			}
		}
	}
	for head := 0; head < len(queue); head++ {
		p := queue[head]
		for _, np := range domain.OddRNeighbors(p) {
			if np.X < 0 || np.Y < 0 || np.X >= m.Width || np.Y >= m.Height || distances[np.Y][np.X] != -2 {
				continue
			}
			distances[np.Y][np.X] = distances[p.Y][p.X] + 1
			queue = append(queue, np)
		}
	}
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			if distances[y][x] < 0 {
				continue
			}
			level := landLevel + min(5, 2*(distances[y][x]+1))
			if level > 255 {
				level = 255
			}
			m.Heights[y][x] = byte(level)
		}
	}
}

// RaiseOuterMountains shapes ONLY the inaccessible outer belt for circular maps
// using exact physical hexagonal radius from MapCenterHex.
func RaiseOuterMountains(m *domain.MapData, players, landLevel int, seed int64) {
	if players == 2 || players == 4 {
		return
	}
	center := domain.MapCenterHex(m.Width, m.Height)
	radius := float64(domain.CircularRadius(m.Width, m.Height))
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			h := domain.HexFromOddR(x, y)
			if playableHex(h, m.Width, m.Height, players) {
				continue
			}
			dist := math.Sqrt(float64(domain.HexRadiusSq(h, center))) - radius
			rise := math.Min(11, math.Max(0, (dist+1)*2.75))
			if dist >= 3 {
				px, py := domain.HexToPixel(h)
				noise := smoothMountainNoise(px, py, seed)
				rise += noise * math.Min(1, math.Max(0, (dist-3)/3))
			}
			level := landLevel + int(math.Round(rise))
			if level > 255 {
				level = 255
			}
			m.Heights[y][x] = byte(level)
		}
	}
	if landLevel == 1 {
		LimitNeighbourSlopes(m, 5)
	}
}

// LimitNeighbourSlopes removes accidental cliffs across true odd-r hex
// neighbours so the SWD editor's max-5 slope rule holds everywhere.
func LimitNeighbourSlopes(m *domain.MapData, maximum int) {
	if maximum < 1 {
		return
	}
	for pass := 0; pass < 32; pass++ {
		changed := false
		for y := 0; y < m.Height; y++ {
			for x := 0; x < m.Width; x++ {
				h := int(m.Heights[y][x])
				for _, np := range domain.OddRNeighbors(Point{X: x, Y: y}) {
					if np.X < 0 || np.Y < 0 || np.X >= m.Width || np.Y >= m.Height {
						continue
					}
					if limit := int(m.Heights[np.Y][np.X]) + maximum; h > limit {
						h = limit
					}
				}
				if h < int(m.Heights[y][x]) {
					m.Heights[y][x] = byte(h)
					changed = true
				}
			}
		}
		if !changed {
			return
		}
	}
}

func mountainHash(x, y int, seed int64) float64 {
	h := uint64(seed) ^ uint64(int64(x)+65536)*0x9e3779b185ebca87 ^ uint64(int64(y)+65536)*0xc2b2ae3d27d4eb4f
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h%10001) / 10000 * 8
}
func smoothMountainNoise(x, y float64, seed int64) float64 {
	const cell = 9.0
	gx, gy := math.Floor(x/cell), math.Floor(y/cell)
	u, v := x/cell-gx, y/cell-gy
	u = u * u * (3 - 2*u)
	v = v * v * (3 - 2*v)
	a := mountainHash(int(gx), int(gy), seed)
	b := mountainHash(int(gx)+1, int(gy), seed)
	c := mountainHash(int(gx), int(gy)+1, seed)
	d := mountainHash(int(gx)+1, int(gy)+1, seed)
	return (a*(1-u)+b*u)*(1-v) + (c*(1-u)+d*u)*v
}
