// Package qrcode implements a pure-Go ISO/IEC 18004 QR Code encoder (Byte mode,
// versions 1–20, error-correction levels L/M/Q/H) with crisp SVG and PNG output
// and zero external dependencies.
package qrcode

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"strings"
)

// Level is the QR error correction level.
type Level string

// Supported QR error-correction levels.
const (
	LevelL Level = "L" // ~7% recovery
	LevelM Level = "M" // ~15% recovery
	LevelQ Level = "Q" // ~25% recovery
	LevelH Level = "H" // ~30% recovery
)

// ParseLevel normalizes a user-provided error-correction string.
func ParseLevel(raw string) (Level, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", "M":
		return LevelM, nil
	case "L":
		return LevelL, nil
	case "Q":
		return LevelQ, nil
	case "H":
		return LevelH, nil
	default:
		return "", fmt.Errorf("qrcode: unknown error correction level %q (use L, M, Q, or H)", raw)
	}
}

func (l Level) formatBits() int {
	switch l {
	case LevelL:
		return 1
	case LevelM:
		return 0
	case LevelQ:
		return 3
	case LevelH:
		return 2
	default:
		return 0
	}
}

// Matrix is a square QR symbol grid where true means a dark module.
type Matrix struct {
	Version int
	Level   Level
	Mask    int
	Size    int
	Modules [][]bool
}

// RenderOptions configures SVG/PNG rendering of a QR matrix.
type RenderOptions struct {
	SizePx     int
	Margin     int
	Foreground string
	Background string
}

const (
	minRenderSize = 128
	maxRenderSize = 2048
	defaultSize   = 512
	defaultMargin = 4
	maxMargin     = 16
	maxPayloadLen = 1800
)

type eccSpec struct {
	ecPerBlock int
	g1Blocks   int
	g1Data     int
	g2Blocks   int
	g2Data     int
}

// versionTable maps [version 1..20][eccIdx: 0=L, 1=M, 2=Q, 3=H] to ISO/IEC 18004
// block geometry (exact standard values).
var versionTable = [21][4]eccSpec{ //nolint:gochecknoglobals // read-only ISO table
	{}, // 0 unused
	{{7, 1, 19, 0, 0}, {10, 1, 16, 0, 0}, {13, 1, 13, 0, 0}, {17, 1, 9, 0, 0}},
	{{10, 1, 34, 0, 0}, {16, 1, 28, 0, 0}, {22, 1, 22, 0, 0}, {28, 1, 16, 0, 0}},
	{{15, 1, 55, 0, 0}, {26, 1, 44, 0, 0}, {18, 2, 17, 0, 0}, {22, 2, 13, 0, 0}},
	{{20, 1, 80, 0, 0}, {18, 2, 32, 0, 0}, {26, 2, 24, 0, 0}, {16, 4, 9, 0, 0}},
	{{26, 1, 108, 0, 0}, {24, 2, 43, 0, 0}, {18, 2, 15, 2, 16}, {22, 2, 11, 2, 12}},
	{{18, 2, 68, 0, 0}, {16, 4, 27, 0, 0}, {24, 4, 19, 0, 0}, {28, 4, 15, 0, 0}},
	{{20, 2, 78, 0, 0}, {18, 4, 31, 0, 0}, {18, 2, 14, 4, 15}, {26, 4, 13, 1, 14}},
	{{24, 2, 97, 0, 0}, {22, 2, 38, 2, 39}, {22, 4, 18, 2, 19}, {26, 4, 14, 2, 15}},
	{{30, 2, 116, 0, 0}, {22, 3, 36, 2, 37}, {20, 4, 16, 4, 17}, {24, 4, 12, 4, 13}},
	{{18, 2, 68, 2, 69}, {26, 4, 43, 1, 44}, {24, 6, 19, 2, 20}, {28, 6, 15, 2, 16}},
	{{20, 4, 81, 0, 0}, {30, 1, 50, 4, 51}, {28, 4, 22, 4, 23}, {24, 3, 12, 8, 13}},
	{{24, 2, 92, 2, 93}, {22, 6, 36, 2, 37}, {26, 4, 20, 6, 21}, {28, 7, 14, 4, 15}},
	{{26, 4, 107, 0, 0}, {22, 8, 37, 1, 38}, {24, 8, 20, 4, 21}, {22, 12, 11, 4, 12}},
	{{30, 3, 115, 1, 116}, {24, 4, 40, 5, 41}, {20, 11, 16, 5, 17}, {24, 11, 12, 5, 13}},
	{{22, 5, 87, 1, 88}, {24, 5, 41, 5, 42}, {30, 5, 24, 7, 25}, {24, 11, 12, 7, 13}},
	{{24, 5, 98, 1, 99}, {28, 7, 45, 3, 46}, {24, 15, 19, 2, 20}, {30, 3, 15, 13, 16}},
	{{28, 1, 107, 5, 108}, {28, 10, 46, 1, 47}, {28, 1, 22, 15, 23}, {28, 2, 14, 17, 15}},
	{{30, 5, 120, 1, 121}, {26, 9, 43, 4, 44}, {28, 17, 22, 1, 23}, {28, 2, 14, 19, 15}},
	{{28, 3, 113, 4, 114}, {26, 3, 44, 11, 45}, {26, 17, 21, 4, 22}, {26, 9, 13, 16, 14}},
	{{28, 3, 107, 5, 108}, {26, 3, 41, 13, 42}, {30, 15, 24, 5, 25}, {28, 15, 15, 10, 16}},
}

var alignmentCenters = [21][]int{ //nolint:gochecknoglobals // read-only ISO table
	nil,
	nil,
	{6, 18},
	{6, 22},
	{6, 26},
	{6, 30},
	{6, 34},
	{6, 22, 38},
	{6, 24, 42},
	{6, 26, 46},
	{6, 28, 50},
	{6, 30, 54},
	{6, 32, 58},
	{6, 34, 62},
	{6, 26, 46, 66},
	{6, 26, 48, 70},
	{6, 26, 50, 74},
	{6, 30, 54, 78},
	{6, 30, 56, 82},
	{6, 30, 58, 86},
	{6, 34, 62, 90},
}

func eccIndex(l Level) int {
	switch l {
	case LevelL:
		return 0
	case LevelM:
		return 1
	case LevelQ:
		return 2
	case LevelH:
		return 3
	default:
		return 1
	}
}

func (s eccSpec) totalDataBytes() int {
	return s.g1Blocks*s.g1Data + s.g2Blocks*s.g2Data
}

// Encode creates a QR Matrix for content at the requested error-correction level.
func Encode(content string, level Level) (*Matrix, error) {
	if content == "" {
		return nil, errors.New("qrcode: content cannot be empty")
	}
	data := []byte(content)
	if len(data) > maxPayloadLen {
		return nil, fmt.Errorf("qrcode: payload too long (%d bytes; max %d)", len(data), maxPayloadLen)
	}
	if level == "" {
		level = LevelM
	}

	ecIdx := eccIndex(level)
	version := 0
	for v := 1; v <= 20; v++ {
		countBits := 8
		if v >= 10 {
			countBits = 16
		}
		neededBits := 4 + countBits + len(data)*8
		if neededBits <= versionTable[v][ecIdx].totalDataBytes()*8 {
			version = v
			break
		}
	}
	if version == 0 {
		return nil, fmt.Errorf("qrcode: payload (%d bytes) exceeds capacity for level %s", len(data), level)
	}

	spec := versionTable[version][ecIdx]
	codewords := buildCodewords(data, version, spec)

	size := version*4 + 17
	baseMods, isFunc := buildFunctionGrid(version, size)
	placeDataBits(baseMods, isFunc, codewords)

	bestMask := 0
	bestPenalty := int(^uint(0) >> 1)
	var bestGrid [][]bool

	for mask := range 8 {
		grid := cloneGrid(baseMods)
		applyMask(grid, isFunc, mask)
		drawFormatBits(grid, level, mask)
		if version >= 7 {
			drawVersionBits(grid, version)
		}
		p := computePenalty(grid)
		if p < bestPenalty {
			bestPenalty = p
			bestMask = mask
			bestGrid = grid
		}
	}

	return &Matrix{
		Version: version,
		Level:   level,
		Mask:    bestMask,
		Size:    size,
		Modules: bestGrid,
	}, nil
}

func buildCodewords(data []byte, version int, spec eccSpec) []byte {
	totalData := spec.totalDataBytes()
	var bits []bool
	appendBits := func(val, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, ((val>>uint(i))&1) != 0)
		}
	}

	// Byte mode indicator 0100.
	appendBits(0b0100, 4)
	countBits := 8
	if version >= 10 {
		countBits = 16
	}
	appendBits(len(data), countBits)
	for _, b := range data {
		appendBits(int(b), 8)
	}

	// Terminator (up to 4 zero bits) and pad to byte boundary.
	capacityBits := totalData * 8
	term := min(4, capacityBits-len(bits))
	appendBits(0, term)
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}

	raw := make([]byte, 0, totalData)
	for i := 0; i < len(bits); i += 8 {
		var v byte
		for j := range 8 {
			if bits[i+j] {
				v |= 1 << uint(7-j)
			}
		}
		raw = append(raw, v)
	}
	padBytes := [2]byte{0xEC, 0x11}
	for i := 0; len(raw) < totalData; i++ {
		raw = append(raw, padBytes[i%2])
	}

	// Split into blocks and compute Reed-Solomon EC bytes.
	totalBlocks := spec.g1Blocks + spec.g2Blocks
	dataBlocks := make([][]byte, 0, totalBlocks)
	ecBlocks := make([][]byte, 0, totalBlocks)
	gen := rsGenerator(spec.ecPerBlock)

	offset := 0
	for range spec.g1Blocks {
		blk := raw[offset : offset+spec.g1Data]
		offset += spec.g1Data
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsRemainder(blk, gen))
	}
	for range spec.g2Blocks {
		blk := raw[offset : offset+spec.g2Data]
		offset += spec.g2Data
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsRemainder(blk, gen))
	}

	// Interleave data codewords, then EC codewords.
	maxDataLen := max(spec.g1Data, spec.g2Data)
	out := make([]byte, 0, totalData+totalBlocks*spec.ecPerBlock)
	for i := range maxDataLen {
		for _, blk := range dataBlocks {
			if i < len(blk) {
				out = append(out, blk[i])
			}
		}
	}
	for i := range spec.ecPerBlock {
		for _, ec := range ecBlocks {
			out = append(out, ec[i])
		}
	}
	return out
}

func gfMul(a, b byte) byte {
	var res byte
	for range 8 {
		if (b & 1) != 0 {
			res ^= a
		}
		hi := (a & 0x80) != 0
		a <<= 1
		if hi {
			a ^= 0x1D // x^8 + x^4 + x^3 + x^2 + 1 (0x11D)
		}
		b >>= 1
	}
	return res
}

func rsGenerator(degree int) []byte {
	poly := make([]byte, degree)
	poly[degree-1] = 1
	var root byte = 1
	for range degree {
		for j := range degree {
			poly[j] = gfMul(poly[j], root)
			if j+1 < degree {
				poly[j] ^= poly[j+1]
			}
		}
		root = gfMul(root, 0x02)
	}
	return poly
}

func rsRemainder(data, gen []byte) []byte {
	rem := make([]byte, len(gen))
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[len(rem)-1] = 0
		for j, g := range gen {
			rem[j] ^= gfMul(g, factor)
		}
	}
	return rem
}

func buildFunctionGrid(version, size int) (mods, isFunc [][]bool) {
	mods = makeGrid(size)
	isFunc = makeGrid(size)
	set := func(x, y int, dark bool) {
		if x >= 0 && y >= 0 && x < size && y < size {
			mods[y][x] = dark
			isFunc[y][x] = true
		}
	}

	// Timing patterns.
	for i := range size {
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}

	// Three 7x7 finder patterns + 1-module white separators.
	drawFinder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				dist := max(absInt(dx), absInt(dy))
				dark := dist != 2 && dist != 4
				set(cx+dx, cy+dy, dark)
			}
		}
	}
	drawFinder(3, 3)
	drawFinder(size-4, 3)
	drawFinder(3, size-4)

	// Alignment patterns.
	centers := alignmentCenters[version]
	for i, cy := range centers {
		for j, cx := range centers {
			if (i == 0 && j == 0) ||
				(i == 0 && j == len(centers)-1) ||
				(i == len(centers)-1 && j == 0) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					dist := max(absInt(dx), absInt(dy))
					set(cx+dx, cy+dy, dist != 1)
				}
			}
		}
	}

	// Reserve format info strips + dark module.
	for i := range 9 {
		if i != 6 {
			set(8, i, false)
			set(i, 8, false)
		}
	}
	for i := range 8 {
		set(size-1-i, 8, false)
		set(8, size-1-i, false)
	}
	set(8, size-8, true) // Dark module.

	// Reserve version info areas for version >= 7.
	if version >= 7 {
		for i := range 6 {
			for j := range 3 {
				set(size-11+j, i, false)
				set(i, size-11+j, false)
			}
		}
	}

	return mods, isFunc
}

func placeDataBits(mods, isFunc [][]bool, codewords []byte) {
	size := len(mods)
	bitIdx := 0
	totalBits := len(codewords) * 8
	upward := true

	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for step := range size {
			y := step
			if upward {
				y = size - 1 - step
			}
			for dx := range 2 {
				x := right - dx
				if isFunc[y][x] {
					continue
				}
				dark := false
				if bitIdx < totalBits {
					dark = ((codewords[bitIdx>>3] >> uint(7-(bitIdx&7))) & 1) != 0
					bitIdx++
				}
				mods[y][x] = dark
			}
		}
		upward = !upward
	}
}

func applyMask(grid, isFunc [][]bool, mask int) {
	size := len(grid)
	for y := range size {
		for x := range size {
			if isFunc[y][x] {
				continue
			}
			var invert bool
			switch mask {
			case 0:
				invert = (x+y)%2 == 0
			case 1:
				invert = y%2 == 0
			case 2:
				invert = x%3 == 0
			case 3:
				invert = (x+y)%3 == 0
			case 4:
				invert = (y/2+x/3)%2 == 0
			case 5:
				invert = (x*y)%2+(x*y)%3 == 0
			case 6:
				invert = ((x*y)%2+(x*y)%3)%2 == 0
			case 7:
				invert = ((x+y)%2+(x*y)%3)%2 == 0
			}
			if invert {
				grid[y][x] = !grid[y][x]
			}
		}
	}
}

func drawFormatBits(grid [][]bool, level Level, mask int) {
	size := len(grid)
	data := (level.formatBits() << 3) | mask
	rem := data
	for range 10 {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := ((data << 10) | rem) ^ 0x5412

	bitAt := func(i int) bool { return ((bits >> uint(i)) & 1) != 0 }

	for i := range 6 {
		grid[i][8] = bitAt(i)
	}
	grid[7][8] = bitAt(6)
	grid[8][8] = bitAt(7)
	grid[8][7] = bitAt(8)
	for i := 9; i < 15; i++ {
		grid[8][14-i] = bitAt(i)
	}
	for i := range 8 {
		grid[8][size-1-i] = bitAt(i)
	}
	for i := 8; i < 15; i++ {
		grid[size-15+i][8] = bitAt(i)
	}
	grid[size-8][8] = true
}

func drawVersionBits(grid [][]bool, version int) {
	size := len(grid)
	rem := version
	for range 12 {
		rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
	}
	bits := (version << 12) | rem
	for i := range 18 {
		dark := ((bits >> uint(i)) & 1) != 0
		a := size - 11 + i%3
		b := i / 3
		grid[b][a] = dark
		grid[a][b] = dark
	}
}

func computePenalty(grid [][]bool) int {
	size := len(grid)
	penalty := 0

	// Rule 1: runs of >= 5 same-color modules in rows and columns.
	for y := range size {
		runLen := 1
		for x := 1; x < size; x++ {
			if grid[y][x] == grid[y][x-1] {
				runLen++
				if runLen == 5 {
					penalty += 3
				} else if runLen > 5 {
					penalty++
				}
			} else {
				runLen = 1
			}
		}
	}
	for x := range size {
		runLen := 1
		for y := 1; y < size; y++ {
			if grid[y][x] == grid[y-1][x] {
				runLen++
				if runLen == 5 {
					penalty += 3
				} else if runLen > 5 {
					penalty++
				}
			} else {
				runLen = 1
			}
		}
	}

	// Rule 2: 2x2 blocks of identical color.
	for y := range size - 1 {
		for x := range size - 1 {
			c := grid[y][x]
			right := grid[y][x+1]
			down := grid[y+1][x]
			diag := grid[y+1][x+1]
			if c == right && right == down && down == diag {
				penalty += 3
			}
		}
	}

	// Rule 4: balance of dark modules vs 50%.
	dark := 0
	for y := range size {
		for x := range size {
			if grid[y][x] {
				dark++
			}
		}
	}
	total := size * size
	k := (absInt(dark*20-total*10) + total - 1) / total
	if k > 0 {
		penalty += (k - 1) * 10
	}
	return penalty
}

// RenderSVG renders m as a crisp standalone SVG string.
func RenderSVG(m *Matrix, opts RenderOptions) (string, error) {
	if m == nil || m.Size == 0 {
		return "", errors.New("qrcode: nil or empty matrix")
	}
	sizePx, margin, fg, bg, err := normalizeRenderOptions(opts)
	if err != nil {
		return "", err
	}
	total := m.Size + margin*2
	var b strings.Builder
	fmt.Fprintf(
		&b,
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" shape-rendering="crispEdges">`,
		total,
		total,
		sizePx,
		sizePx,
	)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="%s"/>`, total, total, bg)
	b.WriteString(`<path fill="`)
	b.WriteString(fg)
	b.WriteString(`" d="`)
	for y := range m.Size {
		for x := range m.Size {
			if m.Modules[y][x] {
				fmt.Fprintf(&b, "M%d,%dh1v1h-1z", x+margin, y+margin)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}

// RenderPNG renders m as a crisp PNG byte slice using Go's stdlib image/png.
func RenderPNG(m *Matrix, opts RenderOptions) ([]byte, error) {
	if m == nil || m.Size == 0 {
		return nil, errors.New("qrcode: nil or empty matrix")
	}
	sizePx, margin, fgHex, bgHex, err := normalizeRenderOptions(opts)
	if err != nil {
		return nil, err
	}
	fgCol, err := parseHexColor(fgHex)
	if err != nil {
		return nil, err
	}
	bgCol, err := parseHexColor(bgHex)
	if err != nil {
		return nil, err
	}

	total := m.Size + margin*2
	img := image.NewPaletted(image.Rect(0, 0, sizePx, sizePx), color.Palette{bgCol, fgCol})
	for py := range sizePx {
		my := py*total/sizePx - margin
		if my < 0 || my >= m.Size {
			continue
		}
		row := m.Modules[my]
		for px := range sizePx {
			mx := px*total/sizePx - margin
			if mx >= 0 && mx < m.Size && row[mx] {
				img.SetColorIndex(px, py, 1)
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("qrcode: encode png: %w", err)
	}
	return buf.Bytes(), nil
}

func normalizeRenderOptions(opts RenderOptions) (sizePx, margin int, fg, bg string, err error) {
	sizePx = opts.SizePx
	if sizePx == 0 {
		sizePx = defaultSize
	}
	if sizePx < minRenderSize || sizePx > maxRenderSize {
		return 0, 0, "", "", fmt.Errorf("qrcode: size must be between %d and %d px", minRenderSize, maxRenderSize)
	}
	margin = opts.Margin
	if margin <= 0 {
		margin = defaultMargin
	}
	if margin > maxMargin {
		margin = maxMargin
	}
	fg = strings.TrimSpace(opts.Foreground)
	if fg == "" {
		fg = "#111215"
	}
	if _, err := parseHexColor(fg); err != nil {
		return 0, 0, "", "", fmt.Errorf("qrcode: invalid foreground color: %w", err)
	}
	bg = strings.TrimSpace(opts.Background)
	if bg == "" {
		bg = "#FFFFFF"
	}
	if _, err := parseHexColor(bg); err != nil {
		return 0, 0, "", "", fmt.Errorf("qrcode: invalid background color: %w", err)
	}
	return sizePx, margin, fg, bg, nil
}

func parseHexColor(raw string) (color.RGBA, error) {
	h := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(h) != 6 {
		return color.RGBA{}, fmt.Errorf("expected #RRGGBB, got %q", raw)
	}
	r, err := strconv.ParseUint(h[0:2], 16, 8)
	if err != nil {
		return color.RGBA{}, fmt.Errorf("invalid hex %q", raw)
	}
	g, err := strconv.ParseUint(h[2:4], 16, 8)
	if err != nil {
		return color.RGBA{}, fmt.Errorf("invalid hex %q", raw)
	}
	b, err := strconv.ParseUint(h[4:6], 16, 8)
	if err != nil {
		return color.RGBA{}, fmt.Errorf("invalid hex %q", raw)
	}
	return color.RGBA{
		R: uint8(r),
		G: uint8(g),
		B: uint8(b),
		A: 0xFF,
	}, nil
}

func makeGrid(n int) [][]bool {
	g := make([][]bool, n)
	for i := range n {
		g[i] = make([]bool, n)
	}
	return g
}

func cloneGrid(src [][]bool) [][]bool {
	dst := make([][]bool, len(src))
	for i, row := range src {
		dst[i] = append([]bool(nil), row...)
	}
	return dst
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
