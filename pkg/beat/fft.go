package beat

import (
	"math"
	"math/bits"
)

// fft is a radix-2 FFT of a fixed power-of-two size, with its tables prepared once.
type fft struct {
	n    int
	rev  []int
	cos  []float64
	sin  []float64
	re   []float64
	im   []float64
	mags []float64
}

func newFFT(n int) *fft {
	f := &fft{
		n: n, rev: make([]int, n), cos: make([]float64, n/2), sin: make([]float64, n/2),
		re: make([]float64, n), im: make([]float64, n), mags: make([]float64, n/2+1),
	}
	shift := bits.UintSize - bits.TrailingZeros(uint(n))
	for i := range f.rev {
		f.rev[i] = int(bits.Reverse(uint(i)) >> shift)
	}
	for i := range f.cos {
		a := -2 * math.Pi * float64(i) / float64(n)
		f.cos[i], f.sin[i] = math.Cos(a), math.Sin(a)
	}
	return f
}

// magnitudes returns the magnitudes of the bins 0..n/2 of a real frame of n samples. The
// slice is reused by the next call.
func (f *fft) magnitudes(frame []float64) []float64 {
	for i, r := range f.rev {
		f.re[i], f.im[i] = frame[r], 0
	}
	for size := 2; size <= f.n; size <<= 1 {
		half, step := size/2, f.n/size
		for start := 0; start < f.n; start += size {
			for j, k := start, 0; j < start+half; j, k = j+1, k+step {
				wr, wi := f.cos[k], f.sin[k]
				br, bi := f.re[j+half], f.im[j+half]
				tr, ti := br*wr-bi*wi, br*wi+bi*wr
				f.re[j+half], f.im[j+half] = f.re[j]-tr, f.im[j]-ti
				f.re[j] += tr
				f.im[j] += ti
			}
		}
	}
	for i := range f.mags {
		f.mags[i] = math.Hypot(f.re[i], f.im[i])
	}
	return f.mags
}
