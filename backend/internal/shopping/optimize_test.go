package shopping

import (
	"fmt"
	"strings"
	"testing"
)

func cents(n int64) *int64 { return &n }

// describe writes a plan as "2×a+1×b rest 50 cost 300" for compact tests.
func describe(p Plan) string {
	var parts []string
	for _, l := range p.Lines {
		parts = append(parts, fmt.Sprintf("%d×%s", l.Count, l.ProductID))
	}
	c := "?"
	if p.CostCents != nil {
		c = fmt.Sprint(*p.CostCents)
	}
	return fmt.Sprintf("%s rest %d cost %s", strings.Join(parts, "+"), p.Rest, c)
}

// O5, O6: the cheapest combination that covers the need, ties to the smaller
// rest, then to fewer packages.
func TestOptimize(t *testing.T) {
	tube200 := PackageOption{"t200", 200, cents(150)}
	tube100 := PackageOption{"t100", 100, cents(90)}
	rice500 := PackageOption{"r500", 500, cents(100)}
	rice1000 := PackageOption{"r1000", 1000, cents(180)}
	free := PackageOption{"free", 400, nil}
	free250 := PackageOption{"free250", 250, nil}
	same1 := PackageOption{"a", 300, cents(100)}
	same2 := PackageOption{"b", 300, cents(100)}
	for _, c := range []struct {
		name    string
		need    int64
		options []PackageOption
		want    string
	}{
		{"150 g + 50 g tomato paste in one tube", 200, []PackageOption{tube200, tube100}, "1×t200 rest 0 cost 150"},
		{"two small tubes cost more", 200, []PackageOption{tube100, tube200}, "1×t200 rest 0 cost 150"},
		{"small need takes the small tube", 80, []PackageOption{tube200, tube100}, "1×t100 rest 20 cost 90"},
		{"big pack is cheaper per gram", 1500, []PackageOption{rice500, rice1000}, "1×r500+1×r1000 rest 0 cost 280"},
		{"cheapest beats smaller rest", 900, []PackageOption{rice500, rice1000}, "1×r1000 rest 100 cost 180"},
		{"no need still buys one package", 0, []PackageOption{rice500, rice1000}, "1×r500 rest 500 cost 100"},
		{"priced products win over unpriced", 400, []PackageOption{free, rice500}, "1×r500 rest 100 cost 100"},
		{"only unpriced: smallest rest", 500, []PackageOption{free, free250}, "2×free250 rest 0 cost ?"},
		{"equal options: the first", 300, []PackageOption{same1, same2}, "1×a rest 0 cost 100"},
		{"no options", 300, nil, " rest -300 cost ?"},
		{"at most 99 packages", 30000, []PackageOption{tube100}, "99×t100 rest -20100 cost 8910"},
	} {
		if got := describe(optimize(c.need, c.options)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// Sizes without a common divisor fall back to single products.
func TestOptimizeLargeTables(t *testing.T) {
	odd := []PackageOption{{"x", 9999991, cents(500)}, {"y", 9999973, cents(400)}}
	if got := describe(optimize(10000000, odd)); got != "2×y rest 9999946 cost 800" {
		t.Errorf("got %q", got)
	}
}
