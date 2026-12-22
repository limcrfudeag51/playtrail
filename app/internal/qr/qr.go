// Package qr draws a QR code (ISO/IEC 18004): bytes, error correction level M, up to 213 characters. That is all the
// two-step login needs, and it keeps the secret in the code on this server instead of with a web service.
package qr

import "errors"

// layout per version at level M: error correction bytes per block, then two groups of (blocks, data bytes per block).
var layout = [][5]int{{}, {10, 1, 16, 0, 0}, {16, 1, 28, 0, 0}, {26, 1, 44, 0, 0}, {18, 2, 32, 0, 0}, {24, 2, 43, 0, 0},
	{16, 4, 27, 0, 0}, {18, 4, 31, 0, 0}, {22, 2, 38, 2, 39}, {22, 3, 36, 2, 37}, {26, 4, 43, 1, 44}}

// align holds the centres of the alignment patterns per version, on both axes.
var align = [][]int{nil, nil, {6, 18}, {6, 22}, {6, 26}, {6, 30}, {6, 34}, {6, 22, 38}, {6, 24, 42}, {6, 26, 46}, {6, 28, 50}}

type grid struct {
	size        int
	dark, fixed [][]bool // fixed: patterns that hold no data and are not masked
}

// Encode returns the modules of the code, row by row; true is dark. The quiet zone around it is up to the caller.
func Encode(text string) ([][]bool, error) {
	version := 0
	for v := 1; v < len(layout); v++ {
		if 4+countBits(v)+8*len(text) <= 8*dataBytes(v) {
			version = v
			break
		}
	}
	if version == 0 {
		return nil, errors.New("qr: text too long")
	}
	g := newGrid(version)
	g.place(codewords(version, text))
	best, low := 0, -1
	for m := range 8 { // the mask that is easiest to read
		g.mask(m)
		g.format(m)
		if p := g.penalty(); low < 0 || p < low {
			best, low = m, p
		}
		g.mask(m) // masking twice undoes it
	}
	g.mask(best)
	g.format(best)
	return g.dark, nil
}

func countBits(version int) int {
	if version >= 10 {
		return 16
	}
	return 8
}

func dataBytes(v int) int { l := layout[v]; return l[1]*l[2] + l[3]*l[4] }

// codewords packs the text, splits it in blocks, adds error correction and interleaves the lot.
func codewords(version int, text string) []byte {
	var bits []bool
	put := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, v>>i&1 == 1)
		}
	}
	put(4, 4) // byte mode
	put(len(text), countBits(version))
	for i := range len(text) {
		put(int(text[i]), 8)
	}
	total := dataBytes(version)
	put(0, min(4, total*8-len(bits)))
	put(0, (8-len(bits)%8)%8)
	data := make([]byte, 0, total)
	for i := 0; i < len(bits); i += 8 {
		b := byte(0)
		for _, on := range bits[i : i+8] {
			b <<= 1
			if on {
				b |= 1
			}
		}
		data = append(data, b)
	}
	for pad := byte(0xEC); len(data) < total; pad ^= 0xEC ^ 0x11 {
		data = append(data, pad)
	}
	l := layout[version]
	gen := generator(l[0])
	var blocks, ecc [][]byte
	for _, group := range [][2]int{{l[1], l[2]}, {l[3], l[4]}} {
		for range group[0] {
			blocks, ecc = append(blocks, data[:group[1]]), append(ecc, remainder(data[:group[1]], gen))
			data = data[group[1]:]
		}
	}
	var out []byte
	for _, set := range [][][]byte{blocks, ecc} {
		for i := range len(set[len(set)-1]) { // the last block is the longest
			for _, b := range set {
				if i < len(b) {
					out = append(out, b[i])
				}
			}
		}
	}
	return out
}

// mul multiplies in GF(256) with the QR polynomial.
func mul(a, b byte) byte {
	r := 0
	for i := 7; i >= 0; i-- {
		r = r<<1 ^ r>>7*0x11D
		r ^= int(b>>i&1) * int(a)
	}
	return byte(r)
}

func generator(degree int) []byte {
	g := make([]byte, degree)
	g[degree-1] = 1
	root := byte(1)
	for range degree {
		for i := range g {
			g[i] = mul(g[i], root)
			if i+1 < degree {
				g[i] ^= g[i+1]
			}
		}
		root = mul(root, 2)
	}
	return g
}

func remainder(data, gen []byte) []byte {
	r := make([]byte, len(gen))
	for _, b := range data {
		f := b ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i := range r {
			r[i] ^= mul(gen[i], f)
		}
	}
	return r
}

func newGrid(version int) *grid {
	n := 17 + 4*version
	g := &grid{size: n, dark: make([][]bool, n), fixed: make([][]bool, n)}
	for y := range n {
		g.dark[y], g.fixed[y] = make([]bool, n), make([]bool, n)
	}
	for i := range n { // timing
		g.set(6, i, i%2 == 0)
		g.set(i, 6, i%2 == 0)
	}
	for _, c := range [][2]int{{3, 3}, {n - 4, 3}, {3, n - 4}} { // the three big squares, with a light edge
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				if x, y := c[0]+dx, c[1]+dy; x >= 0 && x < n && y >= 0 && y < n {
					d := max(abs(dx), abs(dy))
					g.set(x, y, d != 2 && d != 4)
				}
			}
		}
	}
	at := align[version]
	for i, cy := range at {
		for j, cx := range at {
			if i == 0 && (j == 0 || j == len(at)-1) || i == len(at)-1 && j == 0 {
				continue // a big square is there
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					g.set(cx+dx, cy+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	g.format(0) // reserves the place
	if version >= 7 {
		rem := version
		for range 12 {
			rem = rem<<1 ^ rem>>11*0x1F25
		}
		bits := version<<12 | rem
		for i := range 18 {
			on := bits>>i&1 == 1
			a, b := n-11+i%3, i/3
			g.set(a, b, on)
			g.set(b, a, on)
		}
	}
	return g
}

func (g *grid) set(x, y int, on bool) { g.dark[y][x], g.fixed[y][x] = on, true }

// format writes the level (M is 00) and the mask, twice.
func (g *grid) format(mask int) {
	rem := mask
	for range 10 {
		rem = rem<<1 ^ rem>>9*0x537
	}
	bits := (mask<<10 | rem) ^ 0x5412
	on := func(i int) bool { return bits>>i&1 == 1 }
	n := g.size
	for i := range 6 {
		g.set(8, i, on(i))
	}
	g.set(8, 7, on(6))
	g.set(8, 8, on(7))
	g.set(7, 8, on(8))
	for i := 9; i < 15; i++ {
		g.set(14-i, 8, on(i))
	}
	for i := range 8 {
		g.set(n-1-i, 8, on(i))
	}
	for i := 8; i < 15; i++ {
		g.set(8, n-15+i, on(i))
	}
	g.set(8, n-8, true)
}

// place writes the data in columns of two, from the bottom right, up and down.
func (g *grid) place(data []byte) {
	i := 0
	for right := g.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for v := range g.size {
			for j := range 2 {
				x, y := right-j, v
				if (right+1)&2 == 0 {
					y = g.size - 1 - v
				}
				if !g.fixed[y][x] && i < len(data)*8 {
					g.dark[y][x] = data[i/8]>>(7-i%8)&1 == 1
					i++
				}
			}
		}
	}
}

func (g *grid) mask(m int) {
	for y := range g.size {
		for x := range g.size {
			var flip bool
			switch m {
			case 0:
				flip = (x+y)%2 == 0
			case 1:
				flip = y%2 == 0
			case 2:
				flip = x%3 == 0
			case 3:
				flip = (x+y)%3 == 0
			case 4:
				flip = (x/3+y/2)%2 == 0
			case 5:
				flip = x*y%2+x*y%3 == 0
			case 6:
				flip = (x*y%2+x*y%3)%2 == 0
			case 7:
				flip = ((x+y)%2+x*y%3)%2 == 0
			}
			if flip && !g.fixed[y][x] {
				g.dark[y][x] = !g.dark[y][x]
			}
		}
	}
}

// penalty: how hard the code is to read, by the four rules of the standard.
func (g *grid) penalty() int {
	n, p, dark := g.size, 0, 0
	for _, at := range []func(a, b int) bool{func(a, b int) bool { return g.dark[a][b] }, func(a, b int) bool { return g.dark[b][a] }} {
		for a := range n {
			run := 0
			for b := range n {
				if b > 0 && at(a, b) == at(a, b-1) {
					run++
				} else {
					run = 1
				}
				if run == 5 {
					p += 3
				} else if run > 5 {
					p++
				}
				if b+11 <= n { // looks like the edge of a big square
					for _, pat := range []string{"10111010000", "00001011101"} {
						same := true
						for k := range 11 {
							same = same && at(a, b+k) == (pat[k] == '1')
						}
						if same {
							p += 40
						}
					}
				}
			}
		}
	}
	for y := range n {
		for x := range n {
			if g.dark[y][x] {
				dark++
			}
			if x+1 < n && y+1 < n && g.dark[y][x] == g.dark[y][x+1] && g.dark[y][x] == g.dark[y+1][x] && g.dark[y][x] == g.dark[y+1][x+1] {
				p += 3
			}
		}
	}
	return p + abs(dark*20-n*n*10)/(n*n)*10
}

func abs(x int) int { return max(x, -x) }
