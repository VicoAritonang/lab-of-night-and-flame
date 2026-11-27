package stats

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"sort"
	"testing"

	"go.vicoworks.com/agent-reliability-lab/internal/domain"
)

// The reference implementations below are the straightforward O(n²) / sort-
// per-quantile versions the optimized code replaced. The tests pin the
// optimized code to them on random inputs.

func refKrippendorff(units [][]float64, interval bool) any {
	delta := func(a, b float64) float64 {
		if interval {
			return (a - b) * (a - b)
		}
		if a == b {
			return 0
		}
		return 1
	}
	values := []float64{}
	observed, pairable := 0., 0.
	for _, u := range units {
		m := float64(len(u))
		if m < 2 {
			continue
		}
		pairable += m
		values = append(values, u...)
		for i := range u {
			for j := range u {
				if i != j {
					observed += delta(u[i], u[j]) / (m - 1)
				}
			}
		}
	}
	n := float64(len(values))
	if n < 2 {
		return nil
	}
	expected := 0.
	for i := range values {
		for j := range values {
			if i != j {
				expected += delta(values[i], values[j])
			}
		}
	}
	expected /= n * (n - 1)
	if expected == 0 {
		return 1.
	}
	return 1 - (observed/pairable)/expected
}

func refPareto(points []M) []string {
	out := []string{}
	for _, p := range points {
		dominated := false
		for _, q := range points {
			if domain.Num(q["x"]) <= domain.Num(p["x"]) && domain.Num(q["y"]) >= domain.Num(p["y"]) && (domain.Num(q["x"]) < domain.Num(p["x"]) || domain.Num(q["y"]) > domain.Num(p["y"])) {
				dominated = true
				break
			}
		}
		if !dominated {
			out = append(out, domain.Str(p["id"]))
		}
	}
	return out
}

func refBootstrap(xs []float64, seed int64) M {
	r := rand.New(rand.NewSource(seed))
	means := make([]float64, 2000)
	for i := range means {
		for range xs {
			means[i] += xs[r.Intn(len(xs))]
		}
		means[i] /= float64(len(xs))
	}
	return Interval(Mean(xs), Percentile(means, 0.025), Percentile(means, 0.975), len(xs), "bootstrap_95")
}

func TestKrippendorffMatchesPairwiseDefinition(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for trial := 0; trial < 300; trial++ {
		units := make([][]float64, 1+r.Intn(30))
		for i := range units {
			units[i] = make([]float64, r.Intn(6))
			for j := range units[i] {
				units[i][j] = float64(r.Intn(5))
				if trial%3 == 0 {
					units[i][j] += r.Float64() * 100
				}
			}
		}
		for _, interval := range []bool{false, true} {
			got, want := KrippendorffAlpha(units, interval), refKrippendorff(units, interval)
			if (got == nil) != (want == nil) || (got != nil && math.Abs(got.(float64)-want.(float64)) > 1e-9) {
				t.Fatalf("trial %d interval=%v: got %v, want %v", trial, interval, got, want)
			}
		}
	}
}

func TestParetoMatchesPairwiseDefinition(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for trial := 0; trial < 500; trial++ {
		points := make([]M, r.Intn(12))
		for i := range points {
			// A coarse grid produces ties in x, in y and identical points.
			points[i] = M{"id": fmt.Sprint("p", i), "x": float64(r.Intn(5)), "y": float64(r.Intn(5)) / 4}
		}
		got, want := Pareto(points), refPareto(points)
		sort.Strings(want)
		gotSet := append([]string{}, got...)
		sort.Strings(gotSet)
		if !reflect.DeepEqual(gotSet, want) {
			t.Fatalf("trial %d: got %v, want %v (%v)", trial, got, want, points)
		}
		for i := 1; i < len(got); i++ {
			x := func(id string) float64 {
				for _, p := range points {
					if p["id"] == id {
						return p["x"].(float64)
					}
				}
				return 0
			}
			if x(got[i-1]) > x(got[i]) {
				t.Fatalf("not ordered by x: %v", got)
			}
		}
	}
}

func TestBootstrapStreamUnchanged(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	for trial := 0; trial < 20; trial++ {
		xs := make([]float64, 1+r.Intn(200))
		for i := range xs {
			switch trial % 3 {
			case 0:
				xs[i] = float64(r.Intn(2)) // pass/fail
			case 1:
				xs[i] = float64(r.Intn(3) - 1) // paired difference
			default:
				xs[i] = r.Float64() // fractional scores take the float path
			}
		}
		if got, want := Bootstrap(xs, int64(trial)), refBootstrap(xs, int64(trial)); !reflect.DeepEqual(got, want) {
			t.Fatalf("seeded bootstrap changed: %v vs %v", got, want)
		}
	}
}

func TestSummaryAndHistogramMatchPercentile(t *testing.T) {
	xs := []float64{5, 1, math.NaN(), 9, 3, 3, 7}
	s := Summary(xs)
	for key, p := range map[string]float64{"min": 0, "p50": 0.5, "p90": 0.9, "p95": 0.95, "p99": 0.99, "max": 1} {
		a, b := s[key].(float64), Percentile(xs, p).(float64)
		if a != b && !(math.IsNaN(a) && math.IsNaN(b)) {
			t.Fatal(key, a, b)
		}
	}
	if got := Histogram(xs)["edges"].([]float64)[12]; got != 9 {
		t.Fatal("histogram max", got)
	}
}

func BenchmarkKrippendorff(b *testing.B) {
	r := rand.New(rand.NewSource(1))
	units := make([][]float64, 1000)
	for i := range units {
		units[i] = []float64{float64(r.Intn(5)), float64(r.Intn(5)), float64(r.Intn(5))}
	}
	b.Run("pairwise", func(b *testing.B) {
		for b.Loop() {
			refKrippendorff(units, true)
		}
	})
	b.Run("closed-form", func(b *testing.B) {
		for b.Loop() {
			KrippendorffAlpha(units, true)
		}
	})
}

func BenchmarkBootstrap(b *testing.B) {
	passFail, scores := make([]float64, 500), make([]float64, 500)
	for i := range passFail {
		passFail[i], scores[i] = float64(i%2), float64(i%7)/7
	}
	for _, c := range []struct {
		name string
		xs   []float64
	}{{"pass-fail", passFail}, {"scores", scores}} {
		b.Run(c.name+"/before", func(b *testing.B) {
			for b.Loop() {
				refBootstrap(c.xs, 7)
			}
		})
		b.Run(c.name+"/after", func(b *testing.B) {
			for b.Loop() {
				Bootstrap(c.xs, 7)
			}
		})
	}
}

func TestStreamMatchesMathRand(t *testing.T) {
	for _, seed := range []int64{0, 1, 7, -5, 1 << 40, 123456789} {
		for _, n := range []int{1, 2, 3, 7, 64, 100, 1000, 1<<31 - 1, 1 << 30} {
			want, got := rand.New(rand.NewSource(seed)), newStream(seed, n)
			// Uneven chunks cross block refills at different offsets.
			for _, size := range []int{1, 606, 2, 1500, 891} {
				buf := make([]int32, size)
				got.fill(buf)
				for i, b := range buf {
					if a := want.Intn(n); a != int(b) {
						t.Fatalf("seed %d n %d chunk %d draw %d: %d != %d", seed, n, size, i, b, a)
					}
				}
			}
		}
	}
}
