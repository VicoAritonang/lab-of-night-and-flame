package stats

import (
	"math/bits"
	"math/rand"
)

// stream yields exactly the values of rand.New(rand.NewSource(seed)).Intn(n)
// for one fixed n, about twice as fast.
//
// math/rand's source is an additive lagged Fibonacci generator: once its ring
// of 607 values has been cycled, every output is out[k-607] + out[k-273]
// (mod 2⁶⁴). The first 607 outputs come from the genuine source; later ones
// are computed a block of 607 at a time from that recurrence, so seeded
// results stay identical to earlier reports. The rejection-sampling modulo
// uses Lemire's fastmod (two multiplications, exact for 32-bit operands)
// instead of a hardware division.
type stream struct {
	block [607]uint64 // the current block of outputs
	pos   int         // next unread output in block
	n     uint32
	pow2  bool
	limit int32
	magic uint64
}

func newStream(seed int64, n int) *stream {
	m := uint32(n)
	s := &stream{n: m, pow2: m&(m-1) == 0, limit: int32((1 << 31) - 1 - (1<<31)%m), magic: ^uint64(0)/uint64(m) + 1}
	src := rand.NewSource(seed).(rand.Source64)
	for i := range s.block {
		s.block[i] = src.Uint64()
	}
	return s
}

// refill replaces the block with the next 607 outputs, in place: out[k-607]
// is the old value at the same index, out[k-273] the value 334 slots on
// (still old) or 273 slots back (already new).
func (s *stream) refill() {
	b := &s.block
	for i := 0; i < 273; i++ {
		b[i] += b[i+334]
	}
	for i := 273; i < 607; i++ {
		b[i] += b[i-273]
	}
	s.pos = 0
}

// fill sets dst to the next len(dst) values of Rand.Intn(n) (Rand.Int31n,
// rejection sampling). One loop with the generator inlined: a call per draw
// cost as much as the draw itself.
func (s *stream) fill(dst []int32) {
	b, pos := &s.block, s.pos
	n, limit, magic := uint64(s.n), s.limit, s.magic
	for i := range dst {
		var v int32
		for {
			if pos == len(b) {
				s.refill()
				pos = 0
			}
			v = int32((b[pos] & (1<<63 - 1)) >> 32)
			pos++
			if s.pow2 || v <= limit {
				break
			}
		}
		if s.pow2 {
			dst[i] = v & int32(n-1)
		} else {
			hi, _ := bits.Mul64(magic*uint64(v), n)
			dst[i] = int32(hi)
		}
	}
	s.pos = pos
}
