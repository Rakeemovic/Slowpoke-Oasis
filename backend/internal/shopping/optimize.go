package shopping

// PackageOption is a product that may cover a need: its package size in the
// article's base unit and its price (nil = unknown).
type PackageOption struct {
	ProductID     string
	PackageAmount int64
	PriceCents    *int64
}

// PlanLine is a number of packages of one product.
type PlanLine struct {
	PackageOption
	Count int
}

// Plan is what to buy for an item: the packages, the amount bought, the rest
// left over (bought - need, rule O6) and the cost, nil when a price is unknown.
type Plan struct {
	Lines     []PlanLine
	Bought    int64
	Rest      int64
	CostCents *int64
}

// maxDPSteps bounds the table optimize fills; beyond it, it buys a single
// product.
const maxDPSteps = 200000

// optimize finds the cheapest package combination covering need (rule O5).
// Ties go to the smaller rest, then to fewer packages. Products without a
// price count only when none has one; then the smallest rest wins. A plan
// has at most 99 packages; if no combination covers need with that, it buys
// 99 of the largest package. Without options the plan is empty.
func optimize(need int64, options []PackageOption) Plan {
	priced := options[:0:0]
	for _, o := range options {
		if o.PriceCents != nil {
			priced = append(priced, o)
		}
	}
	if len(priced) > 0 {
		options = priced
	}
	if len(options) == 0 {
		return Plan{Rest: -need}
	}
	// Even without a need a plan buys something: one package (rule S8).
	cover := max(need, 1)

	// Work in multiples of the packages' greatest common divisor.
	unit, largest := int64(0), int64(0)
	for _, o := range options {
		unit = gcd(unit, o.PackageAmount)
		largest = max(largest, o.PackageAmount)
	}
	target := (cover + unit - 1) / unit
	size := target + largest/unit
	if size*int64(len(options)) > maxDPSteps {
		// shortcut: huge or odd sizes only compare single products; upgrade if real lists hit it.
		return singleProduct(need, cover, options)
	}

	// best[a] is the cheapest way (then fewest packages) to buy exactly a units.
	type state struct {
		cost, packages int64
		last           int // option index, -1 = unreachable
	}
	best := make([]state, size+1)
	for a := range best {
		best[a].last = -1
	}
	best[0] = state{last: -2}
	for a := int64(1); a <= size; a++ {
		for i, o := range options {
			step := o.PackageAmount / unit
			if step > a || best[a-step].last == -1 {
				continue
			}
			prev := best[a-step]
			c := state{cost: prev.cost + price(o), packages: prev.packages + 1, last: i}
			if cur := best[a]; cur.last == -1 || c.cost < cur.cost || c.cost == cur.cost && c.packages < cur.packages {
				best[a] = c
			}
		}
	}

	pick := int64(-1)
	for a := target; a <= size; a++ {
		s := best[a]
		if s.last == -1 || s.packages > maxPackages {
			continue
		}
		// Within the scan a grows, so the first of equal cost has the smaller rest.
		if pick == -1 || s.cost < best[pick].cost {
			pick = a
		}
	}
	if pick == -1 {
		for _, o := range options {
			if o.PackageAmount == largest {
				return planOf(need, []PlanLine{{o, maxPackages}})
			}
		}
	}
	counts := map[int]int{}
	for a := pick; a > 0; a -= options[best[a].last].PackageAmount / unit {
		counts[best[a].last]++
	}
	var lines []PlanLine
	for i, o := range options {
		if counts[i] > 0 {
			lines = append(lines, PlanLine{o, counts[i]})
		}
	}
	return planOf(need, lines)
}

// singleProduct buys the best single product: cheapest, then smaller rest,
// then fewer packages.
func singleProduct(need, cover int64, options []PackageOption) Plan {
	var best Plan
	for i, o := range options {
		n := min((cover+o.PackageAmount-1)/o.PackageAmount, maxPackages)
		p := planOf(need, []PlanLine{{o, int(n)}})
		c, bc := cost(p), cost(best)
		if i == 0 || c < bc || c == bc && (p.Rest < best.Rest || p.Rest == best.Rest && n < int64(best.Lines[0].Count)) {
			best = p
		}
	}
	return best
}

// planOf sums up the lines of a plan.
func planOf(need int64, lines []PlanLine) Plan {
	p := Plan{Lines: lines}
	var total int64
	known := true
	for _, l := range lines {
		p.Bought += l.PackageAmount * int64(l.Count)
		if l.PriceCents == nil {
			known = false
		} else {
			total += *l.PriceCents * int64(l.Count)
		}
	}
	p.Rest = p.Bought - need
	if known && len(lines) > 0 {
		p.CostCents = &total
	}
	return p
}

func price(o PackageOption) int64 {
	if o.PriceCents == nil {
		return 0
	}
	return *o.PriceCents
}

func cost(p Plan) int64 {
	if p.CostCents == nil {
		return 0
	}
	return *p.CostCents
}

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
