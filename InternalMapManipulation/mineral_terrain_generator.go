package internalmapmanipulation

// MineralTerrainHexMask expands a HexMask of ore capacity by exactly rings
// hexagonal neighbour rings. Zero yields no additional mining ground.
func MineralTerrainHexMask(resource HexMask, rings int) (HexMask, error) {
	return ExpandHexMask(resource, rings)
}

// MineralTerrainMask is the legacy Shape wrapper for MineralTerrainHexMask.
func MineralTerrainMask(resource Shape, rings, players int) (Shape, error) {
	return ExpandShape(resource, rings)
}
