package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	dm "settlers2-final-go/DomainModel"
	engine "settlers2-final-go/InternalMapManipulation"
	"testing"
)

func shapeCount(shape engine.Shape) int {
	count := 0
	for _, row := range shape {
		for _, v := range row {
			if v {
				count++
			}
		}
	}
	return count
}
func connectedShape(shape engine.Shape) bool {
	offsets := [6][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, 1}, {1, -1}}
	n := len(shape)
	startX, startY := -1, -1
	for y, row := range shape {
		for x, yes := range row {
			if yes {
				startX, startY = x, y
				break
			}
		}
		if startX >= 0 {
			break
		}
	}
	if startX < 0 {
		return false
	}
	seen := map[[2]int]bool{{startX, startY}: true}
	q := [][2]int{{startX, startY}}
	for i := 0; i < len(q); i++ {
		for _, o := range offsets {
			nx, ny := q[i][0]+o[0], q[i][1]+o[1]
			key := [2]int{nx, ny}
			if nx >= 0 && ny >= 0 && nx < n && ny < n && shape[ny][nx] && !seen[key] {
				seen[key] = true
				q = append(q, key)
			}
		}
	}
	return len(seen) == shapeCount(shape)
}

func TestRotateMaskCountConnectivityAndDeterminism(t *testing.T) {
	for _, n := range []int{1, 2, 3, 11, 29, 76, 130} {
		source, err := engine.GenerateShape(n, int64(n)*111)
		if err != nil {
			t.Fatal(err)
		}
		for _, degrees := range []float64{0, 60, 72, 120, 144, 180, 216, 240, 288, 300, 360} {
			t.Run(fmt.Sprintf("cells%d-angle%.0f", n, degrees), func(t *testing.T) {
				a, err := engine.RotateMask(degrees, source)
				if err != nil {
					t.Fatal(err)
				}
				b, err := engine.RotateMask(degrees, source)
				if err != nil {
					t.Fatal(err)
				}
				if shapeCount(a) != n || len(a)%2 != 1 || !connectedShape(a) {
					t.Fatalf("rotated mask has %d cells, connected=%v", shapeCount(a), connectedShape(a))
				}
				if !bytes.Equal(encodeShape(a), encodeShape(b)) {
					t.Fatal("mask rotation is nondeterministic")
				}
			})
		}
	}
}
func encodeShape(a engine.Shape) []byte { out, _ := json.Marshal(a); return out }

func TestMiningExpansionExactFullRings(t *testing.T) {
	core, err := engine.GenerateShape(1, 42)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []int{2, 3, 4, 5, 6} {
		prev := 0
		for _, rings := range []int{0, 1, 2, 3, 5, 8} {
			mask, err := engine.MineralTerrainMask(core, rings, p)
			if err != nil {
				t.Fatal(err)
			}
			if got := shapeCount(mask); got <= prev {
				t.Fatalf("players=%d rings=%d count=%d prev=%d", p, rings, got, prev)
			} else {
				prev = got
			}
			if !connectedShape(mask) {
				t.Fatalf("disconnected mining terrain rings=%d", rings)
			}
		}
	}
}

func TestFivePlayerMaskRotationParityAndMiningExpansion(t *testing.T) {
	for _, seed := range []int64{23, 117, 73519} {
		for _, rings := range []int{0, 3} {
			data := buildRotationPayload(5, 109, 55, false)
			var p map[string]any
			if err := json.Unmarshal(data, &p); err != nil {
				t.Fatal(err)
			}
			p["seed"] = seed
			p["rotateResourceMasks"] = true
			p["miningTerrainExpansion"] = rings
			data, _ = json.Marshal(p)
			snap, err := engine.Generate(data)
			if err != nil {
				t.Fatalf("seed=%d rings=%d: %v", seed, rings, err)
			}
			if err := engine.ValidateSWD(snap.SWD); err != nil {
				t.Fatal(err)
			}
			repeated, err := engine.Generate(data)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(snap.SWD, repeated.SWD) {
				t.Fatal("nondeterministic SWD")
			}
		}
	}
}
func TestHexOddRBijectionSextantsAndExactRotations(t *testing.T) {
	// Verify odd-r <-> axial Hex round-trip and true 6-neighbour symmetry.
	for y := -10; y <= 30; y++ {
		for x := -10; x <= 30; x++ {
			h := dm.HexFromOddR(x, y)
			p := h.ToOddR()
			if p.X != x || p.Y != y {
				t.Fatalf("odd-r roundtrip failed: (%d,%d) -> %v -> %v", x, y, h, p)
			}
			for _, np := range dm.OddRNeighbors(p) {
				if dm.OddRHexDist(p, np) != 1 {
					t.Fatalf("odd-r neighbour %v of %v has distance %d", np, p, dm.OddRHexDist(p, np))
				}
			}
		}
	}

	// Verify HexSextant and HexTriant partition the plane around center and map
	// bijectively under Rotate60, while preserving HexRadiusSq.
	center := dm.MapCenterHex(109, 127)
	for dq := -12; dq <= 12; dq++ {
		for dr := -12; dr <= 12; dr++ {
			if dq == 0 && dr == 0 {
				continue
			}
			h := center.Add(dm.Hex{Q: dq, R: dr})
			s0 := dm.HexSextant(h, center)
			t0 := dm.HexTriant(h, center)
			r0 := dm.HexRadiusSq(h, center)
			for k := 1; k < 6; k++ {
				hk := h.Rotate60(center, k)
				if dm.HexRadiusSq(hk, center) != r0 {
					t.Fatalf("Rotate60 changed HexRadiusSq: %d -> %d", r0, dm.HexRadiusSq(hk, center))
				}
				if got := dm.HexSextant(hk, center); got != (s0+k)%6 {
					t.Fatalf("HexSextant(%v) rot %d = %d, want %d", h, k, got, (s0+k)%6)
				}
			}
			for k := 1; k < 3; k++ {
				hk := h.Rotate60(center, 2*k)
				if got := dm.HexTriant(hk, center); got != (t0+k)%3 {
					t.Fatalf("HexTriant(%v) rot %d = %d, want %d", h, k, got, (t0+k)%3)
				}
			}
		}
	}

	// Verify RotateHexMask is an exact 6-cycle for 60° increments (zero repair).
	mask, err := engine.GenerateHexMask(37, 4242)
	if err != nil {
		t.Fatal(err)
	}
	cur := mask
	for step := 1; step <= 6; step++ {
		cur, err = engine.RotateHexMask(60, cur)
		if err != nil {
			t.Fatal(err)
		}
		if cur.Len() != mask.Len() || !engine.ConnectedHexes(cur.Offsets) {
			t.Fatalf("step %d broke count/connectivity", step)
		}
	}
	for i := range mask.Offsets {
		if cur.Offsets[i] != mask.Offsets[i] {
			t.Fatalf("6x60° did not return exact identity at %d: %v vs %v", i, cur.Offsets[i], mask.Offsets[i])
		}
	}
}

func TestFivePlayerVariantPreservesTerrain(t *testing.T) {
	payload := makePayload(5, 109, 92119, true)
	var input map[string]any
	if err := json.Unmarshal(payload, &input); err != nil {
		t.Fatal(err)
	}
	baseline, err := engine.Generate(payload)
	if err != nil {
		t.Fatal(err)
	}
	var preview struct {
		Clusters []dm.CompactDescriptor `json:"clusters"`
	}
	if err := json.Unmarshal(baseline.Preview, &preview); err != nil {
		t.Fatal(err)
	}
	amounts, kinds := make([]int, len(preview.Clusters)), make([]int, len(preview.Clusters))
	for i, c := range preview.Clusters {
		amounts[i] = c.Count / 2
		kinds[i] = c.Type
	}
	amounts[0] = 0 // disable an entire mine cluster; its mountain halo must remain unchanged
	input["variant"] = amounts
	input["variantTypes"] = kinds
	updated, _ := json.Marshal(input)
	changed, err := engine.Generate(updated)
	if err != nil {
		t.Fatal(err)
	}
	w, h := dm.MapDimensions(109, 5)
	cells := w * h
	for _, layer := range []int{0, 1, 2, 3, 8, 9, 12, 13} {
		offset := 2352 + layer*(cells+16) + 16
		if !bytes.Equal(baseline.SWD[offset:offset+cells], changed.SWD[offset:offset+cells]) {
			t.Fatalf("5p variant changed terrain layer %d", layer)
		}
	}
}

func TestInvalidMiningExpansion(t *testing.T) {
	for _, n := range []int{-1, 9} {
		var p map[string]any
		_ = json.Unmarshal(buildRotationPayload(5, 109, 55, true), &p)
		p["miningTerrainExpansion"] = n
		data, _ := json.Marshal(p)
		if _, err := engine.Generate(data); err == nil {
			t.Fatalf("accepted expansion %d", n)
		}
	}
}
