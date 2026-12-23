package internalmapmanipulation

import (
	"encoding/binary"
	"errors"
	"fmt"

	domain "settlers2-final-go/DomainModel"
)

const (
	swdHeaderSize         = 2352
	swdLayerCount         = 14
	swdBlockHeaderSize    = 16
	headquartersType byte = 0x80
)

// swd is the private native-layer record used only by the SWD codec/adapter.
type swd struct {
	b             []byte
	layers        [swdLayerCount][]byte
	size          int
	width, height int
}

func (s swd) layer(i int) []byte { return s.layers[i] }
func (s swd) isWater(i int) bool {
	w := byte(domain.SWDTextureWater)
	return s.layer(1)[i]&domain.SWDTextureIDMask == w && s.layer(2)[i]&domain.SWDTextureIDMask == w
}

func isMountainTexture(v byte) bool {
	switch domain.SWDTexture(v) {
	case domain.SWDTextureMountain1, domain.SWDTextureMountain2, domain.SWDTextureMountain3, domain.SWDTextureMountain4, domain.SWDTextureMountainAlt:
		return true
	default:
		return false
	}
}
func fishByte(v byte) bool          { return (v >= 0x80 && v <= 0x87) || v == 0xf7 }

func newEmptySWD(width, height int) swd {
	s := swd{b: make([]byte, swdHeaderSize), width: width, height: height, size: width * height}
	for i := range s.layers {
		s.layers[i] = make([]byte, s.size)
	}
	return s
}

func (s swd) validate() error {
	if s.width < 1 || s.height < 1 || s.width > 65535 || s.height > 65535 || s.width*s.height != s.size {
		return fmt.Errorf("incorrect map dimensions %dx%d", s.width, s.height)
	}
	if len(s.b) < swdHeaderSize || string(s.b[:10]) != "WORLD_V1.0" {
		return errors.New("invalid WORLD_V1.0 map header")
	}
	if int(binary.LittleEndian.Uint16(s.b[0x92c:])) != s.width || int(binary.LittleEndian.Uint16(s.b[0x92e:])) != s.height {
		return errors.New("map header dimensions differ from map data")
	}
	for i, layer := range s.layers {
		if len(layer) != s.size {
			return fmt.Errorf("layer %d: expected %d cells, got %d", i, s.size, len(layer))
		}
	}
	return nil
}

func encodeSWD(s swd) ([]byte, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	buf := make([]byte, swdHeaderSize+swdLayerCount*(swdBlockHeaderSize+s.size)+1)
	copy(buf[:swdHeaderSize], s.b[:swdHeaderSize])
	offset := swdHeaderSize
	for _, data := range s.layers {
		binary.LittleEndian.PutUint16(buf[offset:], 0x2710)
		binary.LittleEndian.PutUint16(buf[offset+6:], uint16(s.width))
		binary.LittleEndian.PutUint16(buf[offset+8:], uint16(s.height))
		binary.LittleEndian.PutUint16(buf[offset+10:], 1)
		binary.LittleEndian.PutUint32(buf[offset+12:], uint32(s.size))
		copy(buf[offset+swdBlockHeaderSize:], data)
		offset += swdBlockHeaderSize + s.size
	}
	buf[offset] = 0xff
	return buf, nil
}

func parseSwd(buf []byte) (swd, error) {
	if len(buf) < swdHeaderSize+1 || string(buf[:10]) != "WORLD_V1.0" {
		return swd{}, errors.New("invalid SWD header")
	}
	w := int(binary.LittleEndian.Uint16(buf[0x92c:]))
	h := int(binary.LittleEndian.Uint16(buf[0x92e:]))
	if w < 1 || h < 1 || w > 2048 || h > 2048 {
		return swd{}, fmt.Errorf("unsupported SWD dimensions %dx%d", w, h)
	}
	s := newEmptySWD(w, h)
	copy(s.b, buf[:swdHeaderSize])
	expected := swdHeaderSize + swdLayerCount*(swdBlockHeaderSize+s.size) + 1
	if len(buf) != expected {
		return swd{}, fmt.Errorf("invalid SWD file length %d, expected %d", len(buf), expected)
	}
	offset := swdHeaderSize
	for i := 0; i < swdLayerCount; i++ {
		block := buf[offset:]
		if binary.LittleEndian.Uint16(block) != 0x2710 || binary.LittleEndian.Uint16(block[6:]) != uint16(w) || binary.LittleEndian.Uint16(block[8:]) != uint16(h) || binary.LittleEndian.Uint16(block[10:]) != 1 || int(binary.LittleEndian.Uint32(block[12:])) != s.size {
			return swd{}, fmt.Errorf("invalid SWD block %d", i)
		}
		copy(s.layers[i], block[swdBlockHeaderSize:swdBlockHeaderSize+s.size])
		offset += swdBlockHeaderSize + s.size
	}
	if buf[offset] != 0xff {
		return swd{}, errors.New("missing SWD end marker")
	}
	return s, s.validate()
}

func (s swd) rebuildAreasSized() error {
	width, height := s.width, s.height
	areas := s.layer(13)
	for i := range areas {
		areas[i] = 0xff
	}
	clear(s.b[0x5c:0x926])
	areaID := 0
	for i := 0; i < s.size; i++ {
		if areas[i] != 0xff {
			continue
		}
		if areaID >= 250 {
			return errors.New("too many separate water bodies (>250)")
		}
		wt := s.isWater(i)
		q := []int{i}
		areas[i] = byte(areaID)
		for head := 0; head < len(q); head++ {
			at := q[head]
			for _, np := range domain.OddRNeighbors(Point{X: at % width, Y: at / width}) {
				if np.X < 0 || np.Y < 0 || np.X >= width || np.Y >= height {
					continue
				}
				j := np.Y*width + np.X
				if areas[j] == 0xff && s.isWater(j) == wt {
					areas[j] = byte(areaID)
					q = append(q, j)
				}
			}
		}
		o := 0x5c + areaID*9
		s.b[o] = 1
		if wt {
			s.b[o] = 2
		}
		binary.LittleEndian.PutUint16(s.b[o+1:], uint16(i%width))
		binary.LittleEndian.PutUint16(s.b[o+3:], uint16(i/width))
		binary.LittleEndian.PutUint32(s.b[o+5:], uint32(len(q)))
		areaID++
	}
	return nil
}

func validateSWDDimensions(b []byte, expectedW, expectedH int) error {
	s, err := parseSwd(b)
	if err != nil {
		return err
	}
	if s.width != expectedW || s.height != expectedH {
		return fmt.Errorf("SWD has %dx%d, wanted %dx%d", s.width, s.height, expectedW, expectedH)
	}
	for _, o := range []int{0x1e, 0x92c} {
		if int(binary.LittleEndian.Uint16(b[o:])) != expectedW {
			return fmt.Errorf("incorrect width in SWD header at 0x%x", o)
		}
	}
	for _, o := range []int{0x20, 0x92e} {
		if int(binary.LittleEndian.Uint16(b[o:])) != expectedH {
			return fmt.Errorf("incorrect height in SWD header at 0x%x", o)
		}
	}
	return nil
}

func validateStartingPositionsFromBytes(data []byte, players int) error {
	s, err := parseSwd(data)
	if err != nil {
		return err
	}
	return validateStartingPositions(s, players)
}

func validateStartingPositions(s swd, players int) error {
	if int(s.b[0x23]) != players {
		return fmt.Errorf("incorrect SWD player count")
	}
	used := map[int]bool{}
	for k := 0; k < 7; k++ {
		x, y := int(binary.LittleEndian.Uint16(s.b[0x38+2*k:])), int(binary.LittleEndian.Uint16(s.b[0x46+2*k:]))
		if k >= players {
			if x != 65535 || y != 65535 {
				return fmt.Errorf("unexpected HQ %d", k+1)
			}
			continue
		}
		if x < 0 || y < 0 || x >= s.width || y >= s.height {
			return fmt.Errorf("HQ %d outside map", k+1)
		}
		at := y*s.width + x
		if used[at] || s.layer(5)[at] != headquartersType || s.layer(4)[at] != byte(k) || s.isWater(at) || isMountainTexture(s.layer(1)[at]&63) || isMountainTexture(s.layer(2)[at]&63) || s.layer(11)[at] != 0 || s.layer(8)[at]&7 != 4 {
			return fmt.Errorf("invalid HQ %d", k+1)
		}
		used[at] = true
	}
	n := 0
	for i, b := range s.layer(5) {
		if b == headquartersType {
			n++
			if !used[i] {
				return fmt.Errorf("orphan HQ at %d", i)
			}
		}
	}
	if n != players {
		return fmt.Errorf("missing HQ markers: %d/%d", n, players)
	}
	return nil
}
