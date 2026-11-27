package scoring

import "math/bits"

// levenshtein is the edit distance between a and b (unit insert, delete and
// substitute), computed with Myers' bit-parallel algorithm in 64-character
// blocks (Myers 1999; Hyyrö 2003): O(⌈m/64⌉·n) word operations and O(m/64)
// memory for a pattern of m runes, instead of the O(m·n) dynamic programme.
func levenshtein(a, b []rune) int {
	if len(a) > len(b) {
		a, b = b, a // the shorter string is the bit-vector pattern
	}
	m := len(a)
	if m == 0 {
		return len(b)
	}
	blocks := (m + 63) / 64
	// peq[k*blocks+w] marks where the k-th distinct rune occurs in block w.
	ascii := [128]int32{}
	other := map[rune]int32{}
	var peq []uint64
	index := func(r rune, add bool) int32 {
		if r >= 0 && r < 128 {
			if ascii[r] == 0 && add {
				peq = append(peq, make([]uint64, blocks)...)
				ascii[r] = int32(len(peq) / blocks)
			}
			return ascii[r] - 1
		}
		k, ok := other[r]
		if !ok && add {
			peq = append(peq, make([]uint64, blocks)...)
			k = int32(len(peq) / blocks)
			other[r] = k
		}
		return k - 1
	}
	for i, r := range a {
		k := index(r, true)
		peq[int(k)*blocks+i/64] |= 1 << (i % 64)
	}
	pv := make([]uint64, blocks)
	mv := make([]uint64, blocks)
	for w := range pv {
		pv[w] = ^uint64(0)
	}
	last := uint64(1) << ((m - 1) % 64) // the bottom row's bit in the last block
	score := m
	for _, r := range b {
		k := index(r, false)
		hin := 1 // the top row D[0][j] = j grows by one per column
		for w := 0; w < blocks; w++ {
			var eq uint64
			if k >= 0 {
				eq = peq[int(k)*blocks+w]
			}
			p, mm := pv[w], mv[w]
			xv := eq | mm
			if hin < 0 {
				eq |= 1
			}
			sum, _ := bits.Add64(eq&p, p, 0)
			xh := (sum ^ p) | eq
			ph := mm | ^(xh | p)
			mh := p & xh
			high := uint64(1) << 63
			if w == blocks-1 {
				high = last
			}
			hout := 0
			if ph&high != 0 {
				hout = 1
			} else if mh&high != 0 {
				hout = -1
			}
			ph <<= 1
			mh <<= 1
			if hin < 0 {
				mh |= 1
			} else if hin > 0 {
				ph |= 1
			}
			pv[w] = mh | ^(xv | ph)
			mv[w] = ph & xv
			hin = hout
		}
		score += hin
	}
	return score
}
