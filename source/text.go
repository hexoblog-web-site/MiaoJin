package main

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// TextStyle 一个文字对象的完整样式（分类、标题各一份）
type TextStyle struct {
	Font        string  `json:"font"`
	Size        int     `json:"size"`
	Spacing     int     `json:"spacing"`
	LineHeight  float64 `json:"lineHeight"` // 行高倍数，1.2 默认
	Align       string  `json:"align"`      // left / center / right / justify
	Vertical    bool    `json:"vertical"`   // 竖排
	Rotation    float64 `json:"rotation"`   // 旋转角度（度，顺时针）
	Skew        float64 `json:"skew"`       // 倾斜（正数右倾）
	Opacity     float64 `json:"opacity"`    // 0..1
	Fill        string  `json:"fill"`
	Fill2       string  `json:"fill2"`     // 第二色，非空则渐变
	GradAngle   float64 `json:"gradAngle"` // 渐变角度（度，0=自上而下）
	Stroke      string  `json:"stroke"`
	StrokeWidth int     `json:"strokeWidth"`
	StrokePos   string  `json:"strokePos"` // outside / center / inside
	Shadow      bool    `json:"shadow"`
	ShadowColor string  `json:"shadowColor"`
	ShadowDX    int     `json:"shadowDx"`
	ShadowDY    int     `json:"shadowDy"`
	ShadowBlur  int     `json:"shadowBlur"`
	Glow        bool    `json:"glow"`
	GlowColor   string  `json:"glowColor"`
	GlowRadius  int     `json:"glowRadius"`
	MaxWidth    int     `json:"maxWidth"` // 折行宽度，0 表示不折行
}

func (s *TextStyle) normalize() {
	if s.Size <= 0 {
		s.Size = 200
	}
	if s.LineHeight <= 0 {
		s.LineHeight = 1.2
	}
	if s.LineHeight < 0.6 {
		s.LineHeight = 0.6
	}
	if s.LineHeight > 3 {
		s.LineHeight = 3
	}
	switch s.Align {
	case "left", "center", "right", "justify":
	default:
		s.Align = "left"
	}
	switch s.StrokePos {
	case "outside", "center", "inside":
	default:
		s.StrokePos = "outside"
	}
	if s.Opacity <= 0 {
		s.Opacity = 1
	}
	if s.Opacity > 1 {
		s.Opacity = 1
	}
	if s.Fill == "" {
		s.Fill = "#F8D800"
	}
	if s.Stroke == "" {
		s.Stroke = "#000000"
	}
	if s.ShadowColor == "" {
		s.ShadowColor = "#000000"
	}
	if s.GlowColor == "" {
		s.GlowColor = "#FFCC44"
	}
}

/* ============ 布局 ============ */

type textLayout struct {
	lines  []string
	widths []int // 每行（列）像素宽
	lineH  float64
	blockW int
	blockH int
	isVert bool
	ascent float64
	visH   float64
}

// 逐字测量宽度（含字间距）
func measureRun(face font.Face, runes []rune, spacing int) int {
	w := 0
	for _, r := range runes {
		adv, ok := face.GlyphAdvance(r)
		if !ok {
			continue
		}
		w += adv.Ceil() + spacing
	}
	if w > 0 {
		w -= spacing
	}
	return w
}

func layoutText(text string, face font.Face, st TextStyle) textLayout {
	m := face.Metrics()
	ascent := float64(m.Ascent) / 64.0
	descent := float64(m.Descent) / 64.0
	visH := ascent + descent
	if visH <= 0 {
		visH = float64(st.Size)
	}

	lay := textLayout{isVert: st.Vertical, ascent: ascent, visH: visH}
	lay.lineH = float64(st.Size) * st.LineHeight

	if st.Vertical {
		// 竖排：一个字符一"行"（列），单列自上而下
		colStr := strings.ReplaceAll(text, "\n", "")
		runes := []rune(colStr)
		colH := float64(st.Size) + float64(st.Spacing)
		h := colH * float64(len(runes))
		if h > 0 {
			h -= float64(st.Spacing)
		}
		for _, r := range runes {
			adv, ok := face.GlyphAdvance(r)
			w := st.Size
			if ok {
				w = adv.Ceil()
			}
			lay.lines = append(lay.lines, string(r))
			lay.widths = append(lay.widths, w)
		}
		lay.blockW = st.Size
		lay.blockH = int(h + 0.5)
		if lay.blockH <= 0 {
			lay.blockH = st.Size
		}
		return lay
	}

	// 横排：按 \n 分行，超宽则折行（尽量均分，避免末行只剩一两个字）
	paras := strings.Split(text, "\n")
	var lines []string
	for _, p := range paras {
		runes := []rune(p)
		if len(runes) == 0 {
			lines = append(lines, "")
			continue
		}
		if st.MaxWidth <= 0 {
			lines = append(lines, p)
			continue
		}
		// 贪心折行，先得到行数
		var greedy [][]rune
		cur := []rune{}
		for _, r := range runes {
			try := append(append([]rune{}, cur...), r)
			if len(cur) > 0 && measureRun(face, try, st.Spacing) > st.MaxWidth {
				greedy = append(greedy, cur)
				cur = []rune{r}
			} else {
				cur = try
			}
		}
		if len(cur) > 0 {
			greedy = append(greedy, cur)
		}
		// 均分：字数/n 上取整，若每行都放得下就用均分
		if n := len(greedy); n > 1 {
			per := (len(runes) + n - 1) / n
			var even [][]rune
			ok := true
			for i := 0; i < len(runes); i += per {
				end := i + per
				if end > len(runes) {
					end = len(runes)
				}
				seg := runes[i:end]
				if measureRun(face, seg, st.Spacing) > st.MaxWidth {
					ok = false
					break
				}
				even = append(even, seg)
			}
			if ok && len(even) == n {
				greedy = even
			}
		}
		for _, g := range greedy {
			lines = append(lines, string(g))
		}
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	maxW := 0
	for _, ln := range lines {
		w := measureRun(face, []rune(ln), st.Spacing)
		if w > maxW {
			maxW = w
		}
	}
	if st.MaxWidth > maxW {
		maxW = st.MaxWidth
	}
	lay.lines = lines
	for _, ln := range lines {
		lay.widths = append(lay.widths, measureRun(face, []rune(ln), st.Spacing))
	}
	lay.blockW = maxW
	lay.blockH = int(math.Ceil(float64(len(lines)-1)*lay.lineH + visH))
	return lay
}

/* ============ 遮罩工具 ============ */

func alphaFrom(src *image.Alpha) []uint8 {
	out := make([]uint8, src.Bounds().Dx()*src.Bounds().Dy())
	w := src.Bounds().Dx()
	for y := 0; y < src.Bounds().Dy(); y++ {
		for x := 0; x < w; x++ {
			if src.Pix[y*src.Stride+x] != 0 {
				out[y*w+x] = 1
			}
		}
	}
	return out
}

// 腐蚀：仅保留距边缘 >= r 的内部
func erodeMask(src *image.Alpha, r int) *image.Alpha {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewAlpha(image.Rect(0, 0, w, h))
	if r <= 0 {
		copy(dst.Pix, src.Pix)
		return dst
	}
	// 反相：背景为源，求前景像素到最近背景的距离
	bin := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if src.Pix[y*src.Stride+x] == 0 {
				bin[y*w+x] = 1
			}
		}
	}
	dist := edt2d(bin, w, h)
	r2 := float64(r * r)
	for i := range dist {
		if src.Pix[(i/w)*src.Stride+i%w] != 0 && dist[i] >= r2 {
			dst.Pix[(i/w)*dst.Stride+i%w] = 255
		}
	}
	return dst
}

// 盒式模糊（两趟近似高斯），大半径自动降采样保速度
func blurAlpha(src *image.Alpha, r int) *image.Alpha {
	if r <= 0 {
		out := image.NewAlpha(src.Bounds())
		copy(out.Pix, src.Pix)
		return out
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	down := 1
	if r > 8 {
		down = 2
	}
	sw, sh := w/down, h/down
	if sw < 2 || sh < 2 {
		down, sw, sh = 1, w, h
	}
	small := image.NewAlpha(image.Rect(0, 0, sw, sh))
	if down == 1 {
		copy(small.Pix, src.Pix)
	} else {
		xdraw.ApproxBiLinear.Scale(small, small.Bounds(), src, src.Bounds(), draw.Src, nil)
	}
	rr := r / down
	if rr < 1 {
		rr = 1
	}
	// 两轮盒式模糊，近似高斯，避免单轮出现台阶
	tmp := boxBlurA(small, rr, true)
	res := boxBlurA(tmp, rr, false)
	tmp2 := boxBlurA(res, rr, true)
	res = boxBlurA(tmp2, rr, false)

	if down == 1 {
		return res
	}
	out := image.NewAlpha(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(out, out.Bounds(), res, res.Bounds(), draw.Src, nil)
	return out
}

func boxBlurA(src *image.Alpha, r int, horizontal bool) *image.Alpha {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewAlpha(src.Bounds())
	win := r*2 + 1
	if horizontal {
		for y := 0; y < h; y++ {
			sum := 0
			for i := -r; i <= r; i++ {
				x := i
				if x < 0 {
					x = 0
				}
				if x >= w {
					x = w - 1
				}
				sum += int(src.Pix[y*src.Stride+x])
			}
			for x := 0; x < w; x++ {
				dst.Pix[y*dst.Stride+x] = uint8(sum / win)
				addX, subX := x+r+1, x-r
				if addX >= w {
					addX = w - 1
				}
				if subX < 0 {
					subX = 0
				}
				sum += int(src.Pix[y*src.Stride+addX]) - int(src.Pix[y*src.Stride+subX])
			}
		}
		return dst
	}
	for x := 0; x < w; x++ {
		sum := 0
		for i := -r; i <= r; i++ {
			y := i
			if y < 0 {
				y = 0
			}
			if y >= h {
				y = h - 1
			}
			sum += int(src.Pix[y*src.Stride+x])
		}
		for y := 0; y < h; y++ {
			dst.Pix[y*dst.Stride+x] = uint8(sum / win)
			addY, subY := y+r+1, y-r
			if addY >= h {
				addY = h - 1
			}
			if subY < 0 {
				subY = 0
			}
			sum += int(src.Pix[addY*src.Stride+x]) - int(src.Pix[subY*src.Stride+x])
		}
	}
	return dst
}

// 平移遮罩
func shiftMask(src *image.Alpha, dx, dy int) *image.Alpha {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewAlpha(src.Bounds())
	for y := 0; y < h; y++ {
		sy := y - dy
		if sy < 0 || sy >= h {
			continue
		}
		for x := 0; x < w; x++ {
			sx := x - dx
			if sx < 0 || sx >= w {
				continue
			}
			dst.Pix[y*dst.Stride+x] = src.Pix[sy*src.Stride+sx]
		}
	}
	return dst
}

/* ============ 填充 ============ */

func fillWithSolid(layer *image.RGBA, mask *image.Alpha, c color.RGBA, opacity float64) {
	if opacity < 1 {
		a := uint8(float64(c.A) * opacity)
		c = color.RGBA{c.R, c.G, c.B, a}
	}
	draw.DrawMask(layer, layer.Bounds(), image.NewUniform(c), image.Point{}, mask, image.Point{}, draw.Over)
}

func fillWithGradient(layer *image.RGBA, mask *image.Alpha, c1, c2 color.RGBA, angleDeg float64, opacity float64) {
	w, h := layer.Bounds().Dx(), layer.Bounds().Dy()
	src := mask
	if opacity < 1 {
		src = image.NewAlpha(mask.Bounds())
		for i := range mask.Pix {
			src.Pix[i] = uint8(float64(mask.Pix[i]) * opacity)
		}
	}
	rad := angleDeg * math.Pi / 180
	sx, sy := math.Sin(rad), math.Cos(rad) // 0° = 自上而下
	minV := math.Inf(1)
	maxV := math.Inf(-1)
	for _, p := range [][2]float64{{0, 0}, {float64(w), 0}, {0, float64(h)}, {float64(w), float64(h)}} {
		v := p[0]*sx + p[1]*sy
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	span := maxV - minV
	if span < 1 {
		span = 1
	}
	g := image.NewRGBA(layer.Bounds())
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if src.Pix[y*src.Stride+x] == 0 {
				continue
			}
			t := (float64(x)*sx + float64(y)*sy - minV) / span
			if t < 0 {
				t = 0
			}
			if t > 1 {
				t = 1
			}
			r := uint8(float64(c1.R) + (float64(c2.R)-float64(c1.R))*t)
			gc := uint8(float64(c1.G) + (float64(c2.G)-float64(c1.G))*t)
			b := uint8(float64(c1.B) + (float64(c2.B)-float64(c1.B))*t)
			g.Pix[y*g.Stride+x*4+0] = r
			g.Pix[y*g.Stride+x*4+1] = gc
			g.Pix[y*g.Stride+x*4+2] = b
			g.Pix[y*g.Stride+x*4+3] = 255
		}
	}
	draw.DrawMask(layer, layer.Bounds(), g, image.Point{}, src, image.Point{}, draw.Over)
}

/* ============ 主绘制 ============ */

// drawStyledText 在画布上绘制一段带样式的文字块
// anchorX: 水平锚点 0=左 0.5=中 1=右；anchorY: 垂直锚点 0=顶 0.5=中 1=底
func drawStyledText(canvas *image.RGBA, text string, st TextStyle, anchorX, anchorY float64, blockX, blockY int, fc *fontCache, fontPath string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	st.normalize()
	cw, ch := canvas.Bounds().Dx(), canvas.Bounds().Dy()
	face, err := fc.get(fontPath, st.Size)
	if err != nil {
		return err
	}
	lay := layoutText(text, face, st)
	if lay.blockW <= 0 || lay.blockH <= 0 {
		return nil
	}

	// 图层外扩，容纳描边/阴影/发光
	pad := st.StrokeWidth + 8
	if st.Shadow {
		pad = maxInt(pad, st.ShadowBlur*2+absInt(st.ShadowDX)+absInt(st.ShadowDY)+8)
	}
	if st.Glow {
		pad = maxInt(pad, st.GlowRadius*2+8)
	}
	if pad < 16 {
		pad = 16
	}

	layerW := lay.blockW + pad*2
	layerH := lay.blockH + pad*2
	if layerW <= 0 || layerH <= 0 || layerW > cw*2 || layerH > ch*2 {
		return nil
	}

	mask := image.NewAlpha(image.Rect(0, 0, layerW, layerH))
	d := &font.Drawer{Dst: mask, Face: face, Src: image.NewUniform(color.White)}

	contentW := float64(lay.blockW)
	if st.Vertical {
		// 竖排：逐字定位，字符水平居中于列宽
		colH := float64(st.Size) + float64(st.Spacing)
		x := float64(pad) + contentW/2
		y := float64(pad)
		for _, ch := range lay.lines {
			runes := []rune(ch)
			if len(runes) == 0 {
				continue
			}
			r := runes[0]
			adv, ok := face.GlyphAdvance(r)
			aw := float64(st.Size)
			if ok {
				aw = float64(adv.Ceil())
			}
			cx := x - aw/2
			cy := y + float64(st.Size)/2 + (lay.ascent - lay.visH/2)
			d.Dot = fixed.P(int(cx+0.5), int(cy+0.5))
			d.DrawString(string(r))
			y += colH
		}
	} else {
		y := float64(pad)
		for i, ln := range lay.lines {
			runes := []rune(ln)
			if len(runes) == 0 {
				y += lay.lineH
				continue
			}
			lineW := float64(lay.widths[i])
			var startX float64
			switch st.Align {
			case "center":
				startX = float64(pad) + (contentW-lineW)/2
			case "right":
				startX = float64(pad) + contentW - lineW
			default:
				startX = float64(pad)
			}
			// 分散对齐：把剩余空间平均塞进字间距（末行不分散）
			extra := 0.0
			if st.Align == "justify" && len(runes) > 1 && i != len(lay.lines)-1 {
				extra = (contentW - lineW) / float64(len(runes)-1)
			}
			baseline := y + (lay.lineH-lay.visH)/2 + lay.ascent
			d.Dot = fixed.P(int(startX+0.5), int(baseline+0.5))
			step := fixed.I(st.Spacing) + fixed.Int26_6(int(extra*64))
			for _, r := range runes {
				d.DrawString(string(r))
				d.Dot.X += step
			}
			y += lay.lineH
		}
	}

	// 合成图层
	layer := image.NewRGBA(image.Rect(0, 0, layerW, layerH))
	op := st.Opacity

	// 投影
	if st.Shadow && st.ShadowBlur >= 0 {
		sh := shiftMask(mask, st.ShadowDX, st.ShadowDY)
		if st.ShadowBlur > 0 {
			sh = blurAlpha(sh, st.ShadowBlur)
		}
		c := parseHexColor(st.ShadowColor)
		c.A = 255
		fillWithSolid(layer, sh, c, op*0.85)
	}

	// 外发光
	if st.Glow && st.GlowRadius > 0 {
		gl := blurAlpha(mask, st.GlowRadius)
		c := parseHexColor(st.GlowColor)
		c.A = 255
		fillWithSolid(layer, gl, c, op*0.95)
	}

	// 描边
	if st.StrokeWidth > 0 {
		sc := parseHexColor(st.Stroke)
		sc.A = 255
		switch st.StrokePos {
		case "inside":
			inner := erodeMask(mask, st.StrokeWidth)
			ring := image.NewAlpha(mask.Bounds())
			for y := 0; y < layerH; y++ {
				for x := 0; x < layerW; x++ {
					idx := y*mask.Stride + x
					if mask.Pix[idx] != 0 && inner.Pix[idx] == 0 {
						ring.Pix[y*ring.Stride+x] = 255
					}
				}
			}
			fillWithSolid(layer, ring, sc, op)
		case "center":
			fillWithSolid(layer, dilateMask(mask, st.StrokeWidth/2), sc, op)
		default:
			fillWithSolid(layer, dilateMask(mask, st.StrokeWidth), sc, op)
		}
	}

	// 填充
	c1 := parseHexColor(st.Fill)
	if st.Fill2 != "" {
		c2 := parseHexColor(st.Fill2)
		fillWithGradient(layer, mask, c1, c2, st.GradAngle, op)
	} else {
		c1.A = 255
		fillWithSolid(layer, mask, c1, op)
	}

	// 定位粘贴（支持旋转与倾斜）
	left := float64(blockX) - anchorX*float64(lay.blockW) - float64(pad)
	top := float64(blockY) - anchorY*float64(lay.blockH) - float64(pad)

	if st.Rotation == 0 && st.Skew == 0 {
		draw.Draw(canvas, image.Rect(int(left), int(top), int(left)+layerW, int(top)+layerH), layer, image.Point{}, draw.Over)
		return nil
	}

	// 仿射贴图：绕文字块中心旋转 + 水平倾斜
	cx := float64(blockX) + (0.5-anchorX)*float64(lay.blockW)
	cy := float64(blockY) + (0.5-anchorY)*float64(lay.blockH)
	rad := st.Rotation * math.Pi / 180
	cosA, sinA := math.Cos(rad), math.Sin(rad)

	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	halfW, halfH := float64(lay.blockW)/2, float64(lay.blockH)/2
	for _, p := range [][2]float64{{0, 0}, {float64(layerW), 0}, {0, float64(layerH)}, {float64(layerW), float64(layerH)}} {
		lx, ly := p[0]-float64(pad)-halfW, p[1]-float64(pad)-halfH
		lx += st.Skew * ly
		rx := lx*cosA - ly*sinA
		ry := lx*sinA + ly*cosA
		px, py := cx+rx, cy+ry
		if px < minX {
			minX = px
		}
		if px > maxX {
			maxX = px
		}
		if py < minY {
			minY = py
		}
		if py > maxY {
			maxY = py
		}
	}
	x0, y0 := int(math.Floor(minX)), int(math.Floor(minY))
	x1, y1 := int(math.Ceil(maxX)), int(math.Ceil(maxY))
	if x1 <= x0 || y1 <= y0 {
		return nil
	}
	// 逆变换逐像素采样
	inv := 1 / (cosA*cosA + sinA*sinA)
	for py := y0; py < y1; py++ {
		if py < 0 || py >= ch {
			continue
		}
		for px := x0; px < x1; px++ {
			if px < 0 || px >= cw {
				continue
			}
			dx, dy := float64(px)-cx, float64(py)-cy
			lx := (dx*cosA + dy*sinA) * inv
			ly := (-dx*sinA + dy*cosA) * inv
			lx -= st.Skew * ly
			sx := lx + halfW + float64(pad)
			sy := ly + halfH + float64(pad)
			if sx < 0 || sy < 0 || sx >= float64(layerW-1) || sy >= float64(layerH-1) {
				continue
			}
			ix, iy := int(sx), int(sy)
			fx, fy := sx-float64(ix), sy-float64(iy)
			i00 := iy*layer.Stride + ix*4
			i10 := i00 + 4
			i01 := i00 + layer.Stride
			i11 := i01 + 4
			var acc [4]float64
			w00 := (1 - fx) * (1 - fy)
			w10 := fx * (1 - fy)
			w01 := (1 - fx) * fy
			w11 := fx * fy
			for c := 0; c < 4; c++ {
				acc[c] = float64(layer.Pix[i00+c])*w00 + float64(layer.Pix[i10+c])*w10 +
					float64(layer.Pix[i01+c])*w01 + float64(layer.Pix[i11+c])*w11
			}
			if acc[3] < 1 {
				continue
			}
			di := py*canvas.Stride + px*4
			a := acc[3] / 255
			for c := 0; c < 3; c++ {
				dst := float64(canvas.Pix[di+c])
				canvas.Pix[di+c] = uint8(acc[c]*a + dst*(1-a))
			}
			canvas.Pix[di+3] = 255
		}
	}
	return nil
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
