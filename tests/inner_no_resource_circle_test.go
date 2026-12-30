package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"

	dm "settlers2-final-go/DomainModel"
	manip "settlers2-final-go/InternalMapManipulation"
)

func buildInnerCirclePayload(players, diameter, innerDiameter, startRadiusPercent, forestFill int) []byte {
	v, _ := json.Marshal(map[string]any{
		"seed":                    123456,
		"sym":                     players,
		"diameter":                diameter,
		"innerNoResourceDiameter": innerDiameter,
		"startRadiusPercent":      startRadiusPercent,
		"miningTerrainExpansion":  2,
		"lakes":                   3,
		"lakeSize":                20,
		"landLevel":               1,
		"totals":                  []int{80, 40, 20, 40, 18},
		"groups":                  []int{2, 2, 1, 2, 2},
		"emptyMountainTiles":      20,
		"emptyMountainGroups":     2,
		"forest":                  forestFill,
		"forestTiles":             60,
		"forestGroups":            3,
		"animals":                 20,
		"animalGroups":            2,
	})
	return v
}

func TestInnerNoResourceCircleValidationAndBounds(t *testing.T) {
	if got := dm.DefaultInnerNoResourceDiameter(125, 6); got != 10 {
		t.Fatalf("default inner diameter for 125/6p = %d, want 10", got)
	}
	max125 := dm.MaxInnerNoResourceDiameter(125, 6)
	if max125 != 74 {
		t.Fatalf("max inner diameter for 125/6p = %d, want 74", max125)
	}
	if dm.MaxInnerNoResourceDiameter(124, 2) != 0 || dm.MaxInnerNoResourceDiameter(124, 4) != 0 {
		t.Fatal("non-circular symmetries must report max inner diameter 0")
	}

	// Negative values must be rejected for all symmetries.
	for _, players := range []int{2, 3, 4, 5, 6} {
		d := 109
		if players == 2 || players == 4 {
			d = 108
		}
		if _, err := manip.Generate(buildInnerCirclePayload(players, d, -1, 55, 20)); err == nil {
			t.Fatalf("expected negative inner diameter rejection for %dp", players)
		}
	}

	// Values above 70% max must be rejected for circular symmetries.
	for _, players := range []int{3, 5, 6} {
		maxAllowed := dm.MaxInnerNoResourceDiameter(125, players)
		if _, err := manip.Generate(buildInnerCirclePayload(players, 125, maxAllowed+1, 55, 20)); err == nil {
			t.Fatalf("expected rejection above max (%d) for %dp", maxAllowed, players)
		}
	}

	// For 2 and 4 players, the setting does not apply and must match inner=0.
	for _, players := range []int{2, 4} {
		base, err := manip.Generate(buildInnerCirclePayload(players, 108, 0, 55, 20))
		if err != nil {
			t.Fatalf("%dp base failed: %v", players, err)
		}
		ignored, err := manip.Generate(buildInnerCirclePayload(players, 108, 40, 55, 20))
		if err != nil {
			t.Fatalf("%dp with inner diameter should ignore setting, got: %v", players, err)
		}
		if !bytes.Equal(base.SWD, ignored.SWD) {
			t.Fatalf("%dp map changed when innerNoResourceDiameter was set", players)
		}
	}
}

func TestInnerNoResourceCircleEnforcedOnCircularSymmetries(t *testing.T) {
	for _, players := range []int{3, 5, 6} {
		for _, innerD := range []int{10, 36} {
			t.Run(fmt.Sprintf("%dp_inner%d", players, innerD), func(t *testing.T) {
				snap, err := manip.Generate(buildInnerCirclePayload(players, 125, innerD, 65, 40))
				if err != nil {
					t.Fatalf("generate failed: %v", err)
				}
				var preview struct {
					InnerNoResourceDiameter int `json:"innerNoResourceDiameter"`
				}
				if err := json.Unmarshal(snap.Preview, &preview); err != nil {
					t.Fatal(err)
				}
				if preview.InnerNoResourceDiameter != innerD {
					t.Fatalf("preview innerNoResourceDiameter = %d, want %d", preview.InnerNoResourceDiameter, innerD)
				}

				m, err := manip.MapDataFromSWD(snap.SWD)
				if err != nil {
					t.Fatal(err)
				}
				center := dm.MapCenterHex(m.Width, m.Height)
				innerCells := 0
				innerScatteredTrees := 0
				for y := 0; y < m.Height; y++ {
					for x := 0; x < m.Width; x++ {
						h := dm.HexFromOddR(x, y)
						if !dm.InInnerNoResourceCircle(h, center, innerD) {
							continue
						}
						innerCells++
						if m.Textures[y][x] != dm.TextureMeadow {
							t.Fatalf("non-meadow texture %d inside inner circle at (%d,%d)", m.Textures[y][x], x, y)
						}
						r := m.Resources[y][x]
						if r.IsTree() {
							innerScatteredTrees++
						} else if r != dm.ResourceNone && r != dm.ResourceUndergroundWater {
							t.Fatalf("disallowed resource %d inside inner circle at (%d,%d)", r, x, y)
						}
						if m.Animals[y][x] != dm.AnimalNone {
							t.Fatalf("disallowed wildlife %d inside inner circle at (%d,%d)", m.Animals[y][x], x, y)
						}
					}
				}
				if innerCells == 0 {
					t.Fatal("expected non-empty inner circle")
				}
				if innerD >= 36 && innerScatteredTrees == 0 {
					t.Fatal("expected scattered trees (Fill empty grassland) to be allowed inside inner circle")
				}
			})
		}
	}
}

func TestInnerNoResourceCircleIndependentOfHQ(t *testing.T) {
	const innerD = 40
	snap, err := manip.Generate(buildInnerCirclePayload(6, 125, innerD, 15, 25))
	if err != nil {
		t.Fatalf("generate with HQ inside inner circle failed: %v", err)
	}
	m, err := manip.MapDataFromSWD(snap.SWD)
	if err != nil {
		t.Fatal(err)
	}
	center := dm.MapCenterHex(m.Width, m.Height)
	for i, hq := range m.Starts {
		if !dm.InInnerNoResourceCircle(dm.HexFromPoint(hq), center, innerD) {
			t.Fatalf("expected HQ %d at (%d,%d) to remain inside inner circle independently", i+1, hq.X, hq.Y)
		}
		if m.Textures[hq.Y][hq.X] != dm.TextureMeadow || m.Resources[hq.Y][hq.X] != dm.ResourceNone {
			t.Fatalf("HQ %d at (%d,%d) obstructed", i+1, hq.X, hq.Y)
		}
	}
}

func TestInnerNoResourceCircleExcludesCompactForestsWhenScatterDisabled(t *testing.T) {
	const innerD = 36
	for _, players := range []int{3, 5, 6} {
		t.Run(fmt.Sprintf("%dp", players), func(t *testing.T) {
			snap, err := manip.Generate(buildInnerCirclePayload(players, 125, innerD, 65, 0))
			if err != nil {
				t.Fatalf("generate failed: %v", err)
			}
			m, err := manip.MapDataFromSWD(snap.SWD)
			if err != nil {
				t.Fatal(err)
			}
			center := dm.MapCenterHex(m.Width, m.Height)
			for y := 0; y < m.Height; y++ {
				for x := 0; x < m.Width; x++ {
					if !dm.InInnerNoResourceCircle(dm.HexFromOddR(x, y), center, innerD) {
						continue
					}
					if m.Resources[y][x].IsTree() {
						t.Fatalf("compact forest tree leaked into inner circle at (%d,%d)", x, y)
					}
				}
			}
		})
	}
}
