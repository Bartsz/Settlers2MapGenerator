package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"

	dm "settlers2-final-go/DomainModel"
	manip "settlers2-final-go/InternalMapManipulation"
)

func buildHQCountPayload(sym int, hqCount *int, startRadiusPercent int) []byte {
	d := 109
	if sym == 2 || sym == 4 {
		d = 108
	}
	obj := map[string]any{
		"seed":               123456,
		"sym":                sym,
		"diameter":           d,
		"startRadiusPercent": startRadiusPercent,
		"lakes":              3,
		"lakeSize":           25,
		"landLevel":          1,
		"totals":             []int{80, 40, 20, 40, 18},
		"groups":             []int{2, 2, 1, 2, 2},
		"forest":             27,
		"forestTiles":        80,
		"forestGroups":       3,
		"animals":            30,
		"animalGroups":       2,
	}
	if hqCount != nil {
		obj["hqCount"] = *hqCount
	}
	v, _ := json.Marshal(obj)
	return v
}

func TestSixPlayerHQCountValidation(t *testing.T) {
	for _, invalid := range []int{-1, 0, 1, 4, 5, 7} {
		v := invalid
		if _, err := manip.Generate(buildHQCountPayload(6, &v, 55)); err == nil {
			t.Fatalf("expected rejection for sym=6 hqCount=%d", invalid)
		}
	}
	for _, tc := range []struct {
		sym int
		hq  int
	}{
		{2, 3}, {3, 2}, {4, 2}, {5, 3},
	} {
		v := tc.hq
		if _, err := manip.Generate(buildHQCountPayload(tc.sym, &v, 55)); err == nil {
			t.Fatalf("expected rejection for sym=%d hqCount=%d", tc.sym, tc.hq)
		}
	}
}

func TestSixPlayerHQCountPlacementsAndSWD(t *testing.T) {
	baseDefault, err := manip.Generate(buildHQCountPayload(6, nil, 65))
	if err != nil {
		t.Fatalf("default 6p generate failed: %v", err)
	}
	hq6 := 6
	snap6, err := manip.Generate(buildHQCountPayload(6, &hq6, 65))
	if err != nil {
		t.Fatalf("6p/6hq generate failed: %v", err)
	}
	if !bytes.Equal(baseDefault.SWD, snap6.SWD) {
		t.Fatal("explicit hqCount=6 must match default 6-player SWD")
	}
	model6, err := manip.MapDataFromSWD(snap6.SWD)
	if err != nil {
		t.Fatal(err)
	}
	center := dm.MapCenterHex(model6.Width, model6.Height)

	for _, tc := range []struct {
		hqCount         int
		expectedSectors []int
	}{
		{2, []int{0, 3}},
		{3, []int{0, 2, 4}},
		{6, []int{0, 1, 2, 3, 4, 5}},
	} {
		t.Run(fmt.Sprintf("hq_%d", tc.hqCount), func(t *testing.T) {
			hq := tc.hqCount
			snap, err := manip.Generate(buildHQCountPayload(6, &hq, 65))
			if err != nil {
				t.Fatalf("generate failed: %v", err)
			}
			if err := manip.ValidateSWD(snap.SWD); err != nil {
				t.Fatalf("invalid SWD: %v", err)
			}
			if got := int(snap.SWD[0x23]); got != tc.hqCount {
				t.Fatalf("SWD player count byte = %d, want %d", got, tc.hqCount)
			}

			var preview struct {
				HQ       [][]int          `json:"hq"`
				HQCount  int              `json:"hqCount"`
				Symmetry dm.SymmetryStats `json:"symmetryReport"`
			}
			if err := json.Unmarshal(snap.Preview, &preview); err != nil {
				t.Fatal(err)
			}
			if len(preview.HQ) != tc.hqCount || preview.HQCount != tc.hqCount {
				t.Fatalf("preview HQ count = %d / %d, want %d", len(preview.HQ), preview.HQCount, tc.hqCount)
			}
			if preview.Symmetry.Players != 6 || len(preview.Symmetry.Coal) != 6 {
				t.Fatalf("expected 6-sector symmetry report, got %+v", preview.Symmetry)
			}

			m, err := manip.MapDataFromSWD(snap.SWD)
			if err != nil {
				t.Fatal(err)
			}
			if len(m.Starts) != tc.hqCount {
				t.Fatalf("decoded Starts len = %d, want %d", len(m.Starts), tc.hqCount)
			}
			for i, sector := range tc.expectedSectors {
				got := m.Starts[i]
				want := model6.Starts[sector]
				if got != want {
					t.Fatalf("HQ %d at %v, want sector %d position %v", i+1, got, sector, want)
				}
				if gotSector := dm.HexSextant(dm.HexFromPoint(got), center); gotSector != sector {
					t.Fatalf("HQ %d in sextant %d, want %d", i+1, gotSector, sector)
				}
			}

			if tc.hqCount == 2 {
				right, left := m.Starts[0], m.Starts[1]
				cx := (m.Width - 1) / 2
				if !(right.X > cx && left.X < cx) {
					t.Fatalf("expected 2 HQs on right and left of center X=%d, got %v and %v", cx, right, left)
				}
				if dm.HexFromPoint(right).Rotate60(center, 3) != dm.HexFromPoint(left) {
					t.Fatalf("expected 2 HQs to be exact 180-degree opposites around center, got %v and %v", right, left)
				}
			}

			again, err := manip.ToSWD(m)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(again, snap.SWD) {
				t.Fatal("SWD not lossless after decode/encode round-trip")
			}
		})
	}
}

func TestSixPlayerReducedHQCountNearCenterProtection(t *testing.T) {
	for _, hq := range []int{2, 3} {
		v := hq
		snap, err := manip.Generate(buildHQCountPayload(6, &v, 10))
		if err != nil {
			t.Fatalf("hq=%d near center failed: %v", hq, err)
		}
		m, err := manip.MapDataFromSWD(snap.SWD)
		if err != nil {
			t.Fatal(err)
		}
		for i, start := range m.Starts {
			sh := dm.HexFromPoint(start)
			for y := 0; y < m.Height; y++ {
				for x := 0; x < m.Width; x++ {
					if dm.HexDist(dm.HexFromOddR(x, y), sh) <= 3 {
						if m.Textures[y][x] != dm.TextureMeadow || m.Resources[y][x] != dm.ResourceNone || m.Animals[y][x] != dm.AnimalNone {
							t.Fatalf("hq=%d start %d at %v has obstructed protection zone at (%d,%d)", hq, i+1, start, x, y)
						}
					}
				}
			}
		}
	}
}
