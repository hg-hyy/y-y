// Package linediff counts the lines two texts add and delete with the same
// histogram + Myers comparison as the MyGo diff viewer
// (github.com/egoist/mygo/internal/diff, MIT license), so the Diff list's
// +N -M agrees with the hunks the viewer finds. It holds no UI state and can
// run on any goroutine.
package linediff

// Stats counts the lines turning a into b: added lines of b and deleted
// lines of a.
func Stats(a, b []string) (added, deleted int) {
	ia, ib := Intern(a, b)
	d := differ{a: ia, b: ib}
	d.histogram(0, len(ia), 0, len(ib), 0)
	for _, v := range d.da {
		if v {
			deleted++
		}
	}
	for _, v := range d.db {
		if v {
			added++
		}
	}
	return added, deleted
}

// Intern numbers the distinct strings of a and b, equal strings sharing a
// number.
func Intern(a, b []string) ([]int32, []int32) {
	ids := make(map[string]int32, len(a)+len(b))
	conv := func(s []string) []int32 {
		out := make([]int32, len(s))
		for i, v := range s {
			id, ok := ids[v]
			if !ok {
				id = int32(len(ids))
				ids[v] = id
			}
			out[i] = id
		}
		return out
	}
	return conv(a), conv(b)
}

// differ marks the elements of a and b that the hunks change.
type differ struct {
	a, b       []int32
	da, db     []bool // changed elements
	next, cnt  []int  // histogram scratch, by position in a
	recs       map[int32]record
	recsCap    int
	myersV     []int
	myersExtra int
}

type record struct{ first, count int }

func (d *differ) mark(a0, a1, b0, b1 int) {
	if a0 == a1 && b0 == b1 {
		return
	}
	if d.da == nil {
		d.da, d.db = make([]bool, len(d.a)), make([]bool, len(d.b))
	}
	for i := a0; i < a1; i++ {
		d.da[i] = true
	}
	for i := b0; i < b1; i++ {
		d.db[i] = true
	}
}

// maxChain is how often an element may occur in a region of a for the
// histogram algorithm to anchor on it, as git's.
const maxChain = 64

// maxDepth bounds the recursion of histogram, past which a region is
// compared with Myers's algorithm.
const maxDepth = 256

// histogram compares a[a0:a1] with b[b0:b1]: it finds the longest common
// run of elements that occur least often in a, and compares what is
// before and after it the same way.
func (d *differ) histogram(a0, a1, b0, b1, depth int) {
	for {
		// Common prefix and suffix.
		for a0 < a1 && b0 < b1 && d.a[a0] == d.b[b0] {
			a0++
			b0++
		}
		for a0 < a1 && b0 < b1 && d.a[a1-1] == d.b[b1-1] {
			a1--
			b1--
		}
		if a0 == a1 || b0 == b1 {
			d.mark(a0, a1, b0, b1)
			return
		}
		if depth > maxDepth {
			d.myers(a0, a1, b0, b1)
			return
		}
		la0, la1, lb0, lb1, ok := d.lcs(a0, a1, b0, b1)
		if !ok {
			d.myers(a0, a1, b0, b1)
			return
		}
		if la0 == la1 {
			// Nothing in common.
			d.mark(a0, a1, b0, b1)
			return
		}
		depth++
		// Recurse into the smaller side, loop on the other.
		if la0-a0+lb0-b0 < a1-la1+b1-lb1 {
			d.histogram(a0, la0, b0, lb0, depth)
			a0, b0 = la1, lb1
		} else {
			d.histogram(la1, a1, lb1, b1, depth)
			a1, b1 = la0, lb0
		}
	}
}

// lcs finds the longest run common to a[a0:a1] and b[b0:b1] whose
// rarest element occurs least often in a. ok is false when every
// element both have occurs too often in a, for Myers's algorithm.
func (d *differ) lcs(a0, a1, b0, b1 int) (la0, la1, lb0, lb1 int, ok bool) {
	n := a1 - a0
	if cap(d.next) < n {
		d.next, d.cnt = make([]int, n), make([]int, n)
	}
	next, cnt := d.next[:n], d.cnt[:n]
	// Clearing costs the map's capacity: a small region takes a new one.
	if d.recs == nil || d.recsCap > 8*n+64 {
		d.recs, d.recsCap = make(map[int32]record, n), n
	} else {
		clear(d.recs)
	}
	recs := d.recs
	// From the end, so each record's chain goes forward from its first.
	for i := a1 - 1; i >= a0; i-- {
		r, seen := recs[d.a[i]]
		if seen {
			next[i-a0] = r.first
			r.count++
		} else {
			next[i-a0] = -1
			r.count = 1
		}
		r.first = i
		recs[d.a[i]] = r
	}
	// How rare each line is: its record's count in the region, as git's
	// CNT, not the count from it to the region's end, which makes the last
	// of many blank lines look unique.
	for i := a0; i < a1; i++ {
		cnt[i-a0] = recs[d.a[i]].count
	}
	best := maxChain + 1
	common := false
	la0, la1 = a0, a0
	for bi := b0; bi < b1; {
		bnext := bi + 1
		r, found := recs[d.b[bi]]
		if !found {
			bi = bnext
			continue
		}
		common = true
		if r.count > best {
			bi = bnext
			continue
		}
		for as := r.first; as >= 0; {
			s, bs, e, be := as, bi, as+1, bi+1
			rc := cnt[as-a0]
			for s > a0 && bs > b0 && d.a[s-1] == d.b[bs-1] {
				s--
				bs--
				if rc > 1 {
					rc = min(rc, cnt[s-a0])
				}
			}
			for e < a1 && be < b1 && d.a[e] == d.b[be] {
				if rc > 1 {
					rc = min(rc, cnt[e-a0])
				}
				e++
				be++
			}
			if bnext < be {
				bnext = be
			}
			if la1-la0 < e-s || rc < best {
				la0, la1, lb0, lb1, best = s, e, bs, be, rc
			}
			// The next occurrence past this run.
			np := next[as-a0]
			for np >= 0 && np < e {
				np = next[np-a0]
			}
			as = np
		}
		bi = bnext
	}
	if common && best > maxChain {
		return 0, 0, 0, 0, false
	}
	return la0, la1, lb0, lb1, true
}

// Myers's algorithm in linear space, as git's xdiff runs it (xdiffi.c):
// the middle snake of each region splits it in two, until the cost of a
// region passes a limit, where the furthest diagonals reached split it,
// which bounds the time on large unrelated texts at the price of a
// minimal diff.

const (
	maxCostMin = 256 // XDL_MAX_COST_MIN
	lineMax    = int(^uint(0) >> 2)
)

func (d *differ) myers(a0, a1, b0, b1 int) {
	n := len(d.a) + len(d.b) + 3
	if len(d.myersV) < 2*n {
		d.myersV = make([]int, 2*n)
	}
	cost := 1
	for cost*cost < n {
		cost <<= 1
	}
	d.myersExtra = max(cost, maxCostMin)
	d.recsCmp(a0, a1, b0, b1, false)
}

func (d *differ) recsCmp(off1, lim1, off2, lim2 int, needMin bool) {
	for off1 < lim1 && off2 < lim2 && d.a[off1] == d.b[off2] {
		off1++
		off2++
	}
	for off1 < lim1 && off2 < lim2 && d.a[lim1-1] == d.b[lim2-1] {
		lim1--
		lim2--
	}
	if off1 == lim1 || off2 == lim2 {
		d.mark(off1, lim1, off2, lim2)
		return
	}
	i1, i2, minLo, minHi := d.split(off1, lim1, off2, lim2, needMin)
	d.recsCmp(off1, i1, off2, i2, minLo)
	d.recsCmp(i1, lim1, i2, lim2, minHi)
}

// split finds where to split a[off1:lim1] and b[off2:lim2]: the middle
// snake, or past the cost limit the best diagonal reached.
func (d *differ) split(off1, lim1, off2, lim2 int, needMin bool) (int, int, bool, bool) {
	ha1, ha2 := d.a, d.b
	nd := len(d.a) + len(d.b) + 3
	base := len(d.b) + 1
	// Diagonal k is at base+k of each vector.
	vf, vb := d.myersV[:nd], d.myersV[nd:2*nd]
	dmin, dmax := off1-lim2, lim1-off2
	fmid, bmid := off1-off2, lim1-lim2
	odd := (fmid-bmid)&1 != 0
	fmin, fmax := fmid, fmid
	bmin, bmax := bmid, bmid
	vf[base+fmid] = off1
	vb[base+bmid] = lim1
	for ec := 1; ; ec++ {
		// Forward.
		if fmin > dmin {
			fmin--
			vf[base+fmin-1] = -1
		} else {
			fmin++
		}
		if fmax < dmax {
			fmax++
			vf[base+fmax+1] = -1
		} else {
			fmax--
		}
		for k := fmax; k >= fmin; k -= 2 {
			var i1 int
			if vf[base+k-1] >= vf[base+k+1] {
				i1 = vf[base+k-1] + 1
			} else {
				i1 = vf[base+k+1]
			}
			i2 := i1 - k
			for i1 < lim1 && i2 < lim2 && ha1[i1] == ha2[i2] {
				i1++
				i2++
			}
			vf[base+k] = i1
			if odd && bmin <= k && k <= bmax && vb[base+k] <= i1 {
				return i1, i2, true, true
			}
		}
		// Backward.
		if bmin > dmin {
			bmin--
			vb[base+bmin-1] = lineMax
		} else {
			bmin++
		}
		if bmax < dmax {
			bmax++
			vb[base+bmax+1] = lineMax
		} else {
			bmax--
		}
		for k := bmax; k >= bmin; k -= 2 {
			var i1 int
			if vb[base+k-1] < vb[base+k+1] {
				i1 = vb[base+k-1]
			} else {
				i1 = vb[base+k+1] - 1
			}
			i2 := i1 - k
			for i1 > off1 && i2 > off2 && ha1[i1-1] == ha2[i2-1] {
				i1--
				i2--
			}
			vb[base+k] = i1
			if !odd && fmin <= k && k <= fmax && i1 <= vf[base+k] {
				return i1, i2, true, true
			}
		}
		if needMin || ec < d.myersExtra {
			continue
		}
		// Too costly: split where the furthest diagonals got.
		fbest, fbest1 := -1, -1
		for k := fmax; k >= fmin; k -= 2 {
			i1 := min(vf[base+k], lim1)
			i2 := i1 - k
			if lim2 < i2 {
				i1, i2 = lim2+k, lim2
			}
			if fbest < i1+i2 {
				fbest, fbest1 = i1+i2, i1
			}
		}
		bbest, bbest1 := lineMax, lineMax
		for k := bmax; k >= bmin; k -= 2 {
			i1 := max(off1, vb[base+k])
			i2 := i1 - k
			if i2 < off2 {
				i1, i2 = off2+k, off2
			}
			if i1+i2 < bbest {
				bbest, bbest1 = i1+i2, i1
			}
		}
		if (lim1+lim2)-bbest < fbest-(off1+off2) {
			return fbest1, fbest - fbest1, true, false
		}
		return bbest1, bbest - bbest1, false, true
	}
}
