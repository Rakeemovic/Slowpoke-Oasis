package rewards

// levelStarts holds the XP at which each level starts, for levels 1 to 20:
// XP(n) = 5 * (n - 1) * (n + 2) (decided 2026-12-05, rule G6). A table
// rather than the formula, so the values can be read and tuned in one place.
var levelStarts = [...]int{
	0, 20, 50, 90, 140, 200, 270, 350, 440, 540,
	650, 770, 900, 1040, 1190, 1350, 1520, 1700, 1890, 2090,
}

// xpPerLevelAfterTable is what every level after the table costs.
const xpPerLevelAfterTable = 200

// layerStarts holds the first level of each layer: Sand Vaults, Crystal
// Grottos, Sunken City, Star Maw and The Deep (rule G6).
var layerStarts = [...]int{1, 5, 11, 17, 21}

// LevelStart returns the XP at which level starts. Levels below 1 start at 0.
func LevelStart(level int) int {
	if level <= 1 {
		return 0
	}
	if level <= len(levelStarts) {
		return levelStarts[level-1]
	}
	return levelStarts[len(levelStarts)-1] + (level-len(levelStarts))*xpPerLevelAfterTable
}

// LevelFor returns the level reached with xp; level n is floor n of the
// dungeon. There is no highest level.
func LevelFor(xp int) int {
	level := 1
	for LevelStart(level+1) <= xp {
		level++
	}
	return level
}

// LayerFor returns the layer of a level, 1 (Sand Vaults) to 5 (The Deep).
func LayerFor(level int) int {
	layer := 1
	for layer < len(layerStarts) && layerStarts[layer] <= level {
		layer++
	}
	return layer
}
