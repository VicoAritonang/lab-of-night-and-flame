package scoring

import (
	"math/rand"
	"testing"
)

// dpLevenshtein is the textbook dynamic programme the bit-parallel version
// replaced.
func dpLevenshtein(a, b []rune) int {
	last := make([]int, len(b)+1)
	for j := range last {
		last[j] = j
	}
	for i, x := range a {
		row := make([]int, len(b)+1)
		row[0] = i + 1
		for j, y := range b {
			cost := 0
			if x != y {
				cost = 1
			}
			row[j+1] = min(row[j]+1, last[j+1]+1, last[j]+cost)
		}
		last = row
	}
	return last[len(b)]
}

func randomRunes(r *rand.Rand, n int, alphabet []rune) []rune {
	out := make([]rune, n)
	for i := range out {
		out[i] = alphabet[r.Intn(len(alphabet))]
	}
	return out
}

func TestLevenshteinMatchesDP(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	alphabets := [][]rune{[]rune("ab"), []rune("abcdefgh "), []rune("aé漢😀b")}
	// Lengths around the 64-rune block boundaries matter most.
	lengths := []int{0, 1, 2, 7, 63, 64, 65, 127, 128, 129, 200, 300}
	for _, alpha := range alphabets {
		for _, la := range lengths {
			for _, lb := range lengths {
				for k := 0; k < 3; k++ {
					a, b := randomRunes(r, la, alpha), randomRunes(r, lb, alpha)
					if got, want := levenshtein(a, b), dpLevenshtein(a, b); got != want {
						t.Fatalf("|a|=%d |b|=%d: got %d, want %d", la, lb, got, want)
					}
				}
			}
		}
	}
	if levenshtein([]rune("kitten"), []rune("sitting")) != 3 {
		t.Fatal("kitten/sitting")
	}
}

func BenchmarkSimilarity2000(b *testing.B) {
	r := rand.New(rand.NewSource(1))
	alpha := []rune("abcdefghijklmnopqrstuvwxyz ")
	x, y := randomRunes(r, 2000, alpha), randomRunes(r, 2000, alpha)
	b.Run("dp", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			dpLevenshtein(x, y)
		}
	})
	b.Run("bit-parallel", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			levenshtein(x, y)
		}
	})
}
