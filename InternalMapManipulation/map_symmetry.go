package internalmapmanipulation

import (
	"fmt"
	"math"

	domain "settlers2-final-go/DomainModel"
)

type rotationTrig struct{ sin, cos float64 }

var symmetryTrig = func() [7][6]rotationTrig {
	var out [7][6]rotationTrig
	for players := 3; players <= 6; players++ {
		for k := 0; k < players; k++ {
			angle := 2 * math.Pi * float64(k) / float64(players)
			out[players][k] = rotationTrig{sin: math.Sin(angle), cos: math.Cos(angle)}
		}
	}
	return out
}()

// RotatePoint is kept as a compatibility API for existing callers.
func RotatePoint(p Point, player, players int) (Point, error) {
	size := 150
	if players == 3 || players == 5 || players == 6 {
		size = 149
	}
	return RotatePointSized(p, player, players, size)
}

// RotatePointSized maps p from sector 0 to player's sector using the canonical
// rectangular SWD dimensions for (size, players).
func RotatePointSized(p Point, player, players, size int) (Point, error) {
	w, h := domain.MapDimensions(size, players)
	return TransformPoint(p, player, players, w, h)
}

// TransformPoint maps an odd-r map coordinate p from sector 0 to player's
// sector using true hexagonal lattice symmetries:
//   - 2p (even W, even H): exact 180-degree odd-r point reflection (W-1-x, H-1-y).
//   - 4p (even W, odd H): exact odd-r horizontal and vertical hex reflections.
//   - 3p / 6p (odd W, odd H): exact 120° / 60° cube rotations around MapCenterHex.
//   - 5p (odd W, odd H): 72° physical hex rotation rounded with CubeRound.
func TransformPoint(p Point, player, players, width, height int) (Point, error) {
	if players < 2 || players > 6 || player < 0 || player >= players || width < 3 || height < 3 {
		return Point{}, fmt.Errorf("invalid player symmetry or size")
	}
	if player == 0 {
		return p, nil
	}
	if players == 2 {
		return Point{X: width - 1 - p.X, Y: height - 1 - p.Y}, nil
	}
	if players == 4 {
		rx := width - 1 - p.X
		if p.Y&1 == 1 {
			rx = width - 2 - p.X
		}
		switch player {
		case 1:
			return Point{X: rx, Y: p.Y}, nil
		case 2:
			return Point{X: rx, Y: height - 1 - p.Y}, nil
		default:
			return Point{X: p.X, Y: height - 1 - p.Y}, nil
		}
	}
	h := domain.HexFromPoint(p)
	th, err := TransformHex(h, player, players, width, height)
	if err != nil {
		return Point{}, err
	}
	return th.ToOddR(), nil
}

// TransformHex maps an axial Hex from sector 0 to player's sector.
func TransformHex(h Hex, player, players, width, height int) (Hex, error) {
	if players < 2 || players > 6 || player < 0 || player >= players || width < 3 || height < 3 {
		return Hex{}, fmt.Errorf("invalid player symmetry or size")
	}
	if player == 0 {
		return h, nil
	}
	if players == 2 || players == 4 {
		p, err := TransformPoint(h.ToOddR(), player, players, width, height)
		if err != nil {
			return Hex{}, err
		}
		return domain.HexFromPoint(p), nil
	}
	center := domain.MapCenterHex(width, height)
	if players == 6 {
		return h.Rotate60(center, player), nil
	}
	if players == 3 {
		return h.Rotate60(center, 2*player), nil
	}
	// 5 players: rotate in physical hexagonal coordinates and round to nearest hex.
	cpx, cpy := domain.HexToPixel(center)
	px, py := domain.HexToPixel(h)
	dx, dy := px-cpx, py-cpy
	trig := symmetryTrig[players][player]
	rx := cpx + dx*trig.cos - dy*trig.sin
	ry := cpy + dx*trig.sin + dy*trig.cos
	return domain.PixelToHex(rx, ry), nil
}

func ownerOfPoint(p Point, players, width, height int) int {
	if players == 2 {
		if p.X >= width/2 {
			return 0
		}
		return 1
	}
	if players == 4 {
		halfW := width / 2
		cy := height / 2
		if p.Y == cy {
			return -1
		}
		if p.Y&1 == 1 && (p.X == halfW-1 || p.X == width-1) {
			return -1
		}
		right := p.X >= halfW
		bottom := p.Y > cy
		if right && bottom {
			return 0
		}
		if !right && bottom {
			return 1
		}
		if !right && !bottom {
			return 2
		}
		return 3
	}
	return ownerOfHex(domain.HexFromPoint(p), players, width, height)
}

func ownerOfHex(h Hex, players, width, height int) int {
	if players == 2 || players == 4 {
		return ownerOfPoint(h.ToOddR(), players, width, height)
	}
	center := domain.MapCenterHex(width, height)
	if h == center {
		return -1
	}
	if players == 6 {
		return domain.HexSextant(h, center)
	}
	if players == 3 {
		return domain.HexTriant(h, center)
	}
	// 5 players: physical hex polar wedges centered on 0°, 72°, 144°, 216°, 288°.
	cpx, cpy := domain.HexToPixel(center)
	px, py := domain.HexToPixel(h)
	angle := math.Atan2(py-cpy, px-cpx)
	wedge := 2 * math.Pi / float64(players)
	return int(math.Floor((angle+wedge/2+2*math.Pi)/wedge)) % players
}

func inMasterSectorHex(h Hex, players, width, height int) bool {
	return ownerOfHex(h, players, width, height) == 0
}
