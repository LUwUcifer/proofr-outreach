package matcher

import (
	"encoding/binary"
	"math"
)

// EncodeVec serialises a float32 vector to little-endian bytes for the
// embedding BLOB columns.
func EncodeVec(v []float32) []byte {
	b := make([]byte, len(v)*4)
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(f))
	}
	return b
}

// DecodeVec is the inverse of EncodeVec. Returns nil for empty or malformed.
func DecodeVec(b []byte) []float32 {
	if len(b) == 0 || len(b)%4 != 0 {
		return nil
	}
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return out
}

// Cosine returns cosine similarity clamped to [0,1]. The fallback embedder
// produces non-negative vectors (cos>=0 by construction); for a real model
// negative cosines are treated as "unrelated" and clamped to 0.
func Cosine(a, b []float32) float64 {
	n := min(len(b), len(a))
	if n == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range n {
		x, y := float64(a[i]), float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return 0
	}
	c := dot / (math.Sqrt(na) * math.Sqrt(nb))
	if c < 0 {
		return 0
	}
	if c > 1 {
		return 1
	}
	return c
}
