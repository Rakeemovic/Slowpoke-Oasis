package rewards

import "testing"

func TestLevelTableFollowsTheCurve(t *testing.T) {
	// The table must match XP(n) = 5 * (n - 1) * (n + 2) for levels 2 to 20.
	for n := 2; n <= 20; n++ {
		if got, want := LevelStart(n), 5*(n-1)*(n+2); got != want {
			t.Errorf("LevelStart(%d) = %d, want %d", n, got, want)
		}
	}
}

func TestLevelFor(t *testing.T) {
	for _, tc := range []struct{ xp, level int }{
		{0, 1}, {19, 1}, {20, 2}, {49, 2}, {50, 3},
		{2089, 19}, {2090, 20}, {2289, 20}, {2290, 21}, {2490, 22}, {4090, 30},
	} {
		if got := LevelFor(tc.xp); got != tc.level {
			t.Errorf("LevelFor(%d) = %d, want %d", tc.xp, got, tc.level)
		}
	}
}

func TestLevelStartAfterTheTable(t *testing.T) {
	for _, tc := range []struct{ level, xp int }{{1, 0}, {21, 2290}, {22, 2490}, {30, 4090}} {
		if got := LevelStart(tc.level); got != tc.xp {
			t.Errorf("LevelStart(%d) = %d, want %d", tc.level, got, tc.xp)
		}
	}
}

func TestLayerFor(t *testing.T) {
	for _, tc := range []struct{ level, layer int }{
		{1, 1}, {4, 1}, {5, 2}, {10, 2}, {11, 3}, {16, 3}, {17, 4}, {20, 4}, {21, 5}, {99, 5},
	} {
		if got := LayerFor(tc.level); got != tc.layer {
			t.Errorf("LayerFor(%d) = %d, want %d", tc.level, got, tc.layer)
		}
	}
}
