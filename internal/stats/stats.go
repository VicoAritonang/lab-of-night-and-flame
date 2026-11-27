package stats

import (
	"go.vicoworks.com/agent-reliability-lab/internal/domain"
	"math"
	"sort"
)

type M = domain.M

func Interval(est, lo, hi any, n int, method string) M {
	return M{"estimate": est, "low": lo, "high": hi, "n": n, "method": method}
}
func Wilson(k, n int) M {
	if n == 0 {
		return Interval(nil, nil, nil, 0, "wilson_95")
	}
	p, z := float64(k)/float64(n), 1.959963984540054
	d := 1 + z*z/float64(n)
	mid := (p + z*z/(2*float64(n))) / d
	half := z * math.Sqrt(p*(1-p)/float64(n)+z*z/(4*float64(n*n))) / d
	lo, hi := math.Max(0, mid-half), math.Min(1, mid+half)
	if k == 0 {
		lo = 0
	}
	if k == n {
		hi = 1
	}
	return Interval(p, lo, hi, n, "wilson_95")
}
func Percentile(xs []float64, p float64) any {
	if len(xs) == 0 {
		return nil
	}
	v := append([]float64{}, xs...)
	sort.Float64s(v)
	return percentileSorted(v, p)
}

// percentileSorted interpolates linearly within an already sorted sample.
func percentileSorted(v []float64, p float64) float64 {
	at := p * float64(len(v)-1)
	i := int(at)
	if i == len(v)-1 {
		return v[i]
	}
	return v[i] + (v[i+1]-v[i])*(at-float64(i))
}
func Mean(xs []float64) any {
	if len(xs) == 0 {
		return nil
	}
	sum := 0.
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}
func Bootstrap(xs []float64, seed int64) M {
	if len(xs) == 0 {
		return Interval(nil, nil, nil, 0, "bootstrap_95")
	}
	// The resampling stream (math/rand's Intn) is part of the reported
	// result: stream reproduces it exactly, so a seed gives earlier reports.
	if len(xs) >= 1<<31 {
		return Interval(Mean(xs), nil, nil, len(xs), "bootstrap_95")
	}
	r := newStream(seed, len(xs))
	n := len(xs)
	means := make([]float64, 2000)
	idx := make([]int32, n)
	ints, whole := integral(xs)
	for i := range means {
		r.fill(idx)
		if whole {
			// Pass/fail outcomes and paired differences are whole numbers:
			// their float sums are exact in any order, so an integer
			// accumulator gives bit-identical means faster.
			var sum int64
			for _, j := range idx {
				sum += ints[j]
			}
			means[i] = float64(sum) / float64(n)
		} else {
			sum := 0.
			for _, j := range idx {
				sum += xs[j]
			}
			means[i] = sum / float64(n)
		}
	}
	sort.Float64s(means)
	return Interval(Mean(xs), percentileSorted(means, 0.025), percentileSorted(means, 0.975), n, "bootstrap_95")
}

// integral converts xs to integers when every value is a whole number small
// enough that no resampled sum can exceed 2⁵³ (where float sums stay exact).
func integral(xs []float64) ([]int64, bool) {
	limit := float64(int64(1)<<53) / float64(len(xs))
	out := make([]int64, len(xs))
	for i, x := range xs {
		if x != math.Trunc(x) || math.Abs(x) > limit {
			return nil, false
		}
		out[i] = int64(x)
	}
	return out, true
}
func Paired(a, b []float64, seed int64) M {
	if len(a) != len(b) || len(a) == 0 {
		return Interval(nil, nil, nil, 0, "paired_bootstrap_95")
	}
	d := make([]float64, len(a))
	for i := range a {
		d[i] = b[i] - a[i]
	}
	iv := Bootstrap(d, seed)
	iv["method"] = "paired_bootstrap_95"
	return iv
}
func McNemar(w, l int) any {
	n := w + l
	if n == 0 {
		return nil
	}
	small := domain.Min(w, l)
	sum := 0.
	ln, _ := math.Lgamma(float64(n + 1))
	for k := 0; k <= small; k++ {
		lk, _ := math.Lgamma(float64(k + 1))
		lr, _ := math.Lgamma(float64(n - k + 1))
		sum += math.Exp(ln - lk - lr - float64(n)*math.Ln2)
	}
	return math.Min(1, 2*sum)
}
func PassK(n, c, k int) any {
	if k > n || k < 1 {
		return nil
	}
	if n-c < k {
		return 1.
	}
	p := 1.
	for i := 0; i < k; i++ {
		p *= float64(n-c-i) / float64(n-i)
	}
	return 1 - p
}

var summaryQuantiles = [...]struct {
	key string
	p   float64
}{{"min", 0}, {"p50", 0.5}, {"p90", 0.9}, {"p95", 0.95}, {"p99", 0.99}, {"max", 1}}

// Summary sorts the sample once for all quantiles.
func Summary(xs []float64) M {
	m := M{"n": len(xs), "mean": Mean(xs)}
	if len(xs) == 0 {
		for _, q := range summaryQuantiles {
			m[q.key] = nil
		}
		return m
	}
	v := append([]float64{}, xs...)
	sort.Float64s(v)
	for _, q := range summaryQuantiles {
		m[q.key] = percentileSorted(v, q.p)
	}
	return m
}
func Histogram(xs []float64) M {
	if len(xs) == 0 {
		return M{"edges": []float64{}, "counts": []int{}}
	}
	// The largest non-NaN value (what sorting would put last), in one pass.
	max := math.NaN()
	for _, x := range xs {
		if !math.IsNaN(x) && (math.IsNaN(max) || x > max) {
			max = x
		}
	}
	if max <= 0 {
		max = 1
	}
	edges := make([]float64, 13)
	counts := make([]int, 12)
	for i := range edges {
		edges[i] = max * float64(i) / 12
	}
	for _, x := range xs {
		i := domain.Min(11, int(x/max*12))
		if i < 0 {
			i = 0
		}
		counts[i]++
	}
	return M{"edges": edges, "counts": counts}
}

// Pareto returns the ids of the points no other point dominates (x no larger
// and y no smaller, one of them strictly), ordered by x. Sorting by x and
// sweeping the best y seen so far makes it O(n log n).
func Pareto(points []M) []string {
	type pt struct {
		id   string
		x, y float64
		at   int
	}
	pts := make([]pt, 0, len(points))
	out := []string{}
	nanX := []string{}
	for i, p := range points {
		q := pt{domain.Str(p["id"]), domain.Num(p["x"]), domain.Num(p["y"]), i}
		if math.IsNaN(q.x) {
			// Never compares, so it neither dominates nor is dominated.
			nanX = append(nanX, q.id)
		} else {
			pts = append(pts, q)
		}
	}
	sort.SliceStable(pts, func(i, j int) bool { return pts[i].x < pts[j].x })
	best := math.Inf(-1) // max y among points with a strictly smaller x
	for i := 0; i < len(pts); {
		j, groupBest := i, math.Inf(-1)
		for ; j < len(pts) && pts[j].x == pts[i].x; j++ {
			if pts[j].y > groupBest {
				groupBest = pts[j].y
			}
		}
		for _, p := range pts[i:j] {
			// NaN y is never dominated; the comparisons below are false for it.
			if !(best >= p.y) && !(groupBest > p.y) {
				out = append(out, p.id)
			}
		}
		if groupBest > best {
			best = groupBest
		}
		i = j
	}
	return append(out, nanX...)
}
