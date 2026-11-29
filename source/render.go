package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	stdpng "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/webp"
)

const (
	canvasW     = 1920
	canvasH     = 1080
	maxJPEGSize = 200 * 1024
)

// CoverConfig 封面生成配置，由前端提交
type CoverConfig struct {
	Background          string  `json:"background"`
	Character           string  `json:"character"`
	CharX               int     `json:"charX"`
	CharY               int     `json:"charY"`
	CharScale           float64 `json:"charScale"`
	Category            string  `json:"category"`
	Title               string  `json:"title"`
	FontFile            string  `json:"fontFile"`
	CategoryFont        string  `json:"categoryFont"`
	TitleFont           string  `json:"titleFont"`
	CategorySize        int     `json:"categorySize"`
	TitleSize           int     `json:"titleSize"`
	CategoryColor       string  `json:"categoryColor"`
	TitleColor          string  `json:"titleColor"`
	StrokeColor         string  `json:"strokeColor"`
	StrokeWidth         int     `json:"strokeWidth"`
	CategoryStroke      string  `json:"categoryStroke"`
	TitleStroke         string  `json:"titleStroke"`
	CategoryStrokeWidth int     `json:"categoryStrokeWidth"`
	TitleStrokeWidth    int     `json:"titleStrokeWidth"`
	CategoryX           int     `json:"categoryX"`
	CategoryY           int     `json:"categoryY"`
	TitleX              int     `json:"titleX"`
	TitleY              int     `json:"titleY"`
	TitleBottom         int     `json:"titleBottom"`
	CategorySpacing     int     `json:"categorySpacing"`
	TitleSpacing        int     `json:"titleSpacing"`
	LetterSpacing       int     `json:"letterSpacing"`
	AutoLayout          bool    `json:"autoLayout"`
	Quality             int     `json:"quality"`
	Width               int     `json:"width"`
	Height              int     `json:"height"`

	// 新版完整样式（优先于上面的扁平字段）
	CategoryStyle TextStyle `json:"categoryStyle"`
	TitleStyle    TextStyle `json:"titleStyle"`
}

// 版面基准：所有默认坐标、字号都按 1920×1080 标定，换尺寸时整体等比缩放
const (
	baseW = 1920
	baseH = 1080
)

type SizePreset struct {
	Name string `json:"name"`
	W    int    `json:"w"`
	H    int    `json:"h"`
}

var sizePresets = []SizePreset{
	{"横版 16:9 · 1920×1080", 1920, 1080},
	{"竖版 3:4 · 1080×1440", 1080, 1440},
	{"竖版 9:16 · 1080×1920", 1080, 1920},
	{"竖版 3:4 · 1440×1920", 1440, 1920},
	{"方图 1:1 · 1440×1440", 1440, 1440},
}

// 解析 "1080x1440" 这类尺寸串，也接受预设名
func parseSize(s string) (int, int, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return baseW, baseH, true
	}
	for _, p := range sizePresets {
		if strings.ToLower(p.Name) == s {
			return p.W, p.H, true
		}
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == 'x' || r == '*' || r == '×' || r == ':' })
	if len(parts) == 2 {
		w, e1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		h, e2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		if e1 == nil && e2 == nil && w >= 200 && h >= 200 && w <= 8000 && h <= 8000 {
			return w, h, true
		}
	}
	return 0, 0, false
}

func (c CoverConfig) dims() (int, int) {
	if c.Width <= 0 || c.Height <= 0 {
		return baseW, baseH
	}
	return c.Width, c.Height
}

// scaleConfig 把以 1920×1080 标定的版面参数缩放到目标尺寸。
// 横向量（字号、X、字距、描边、缩放）按宽度比缩，纵向量（Y、距底）按高度比缩，
// 这样竖版、方图也能保持参考图的留白比例。
func scaleConfig(cfg CoverConfig, w, h int) CoverConfig {
	if w == baseW && h == baseH {
		return cfg
	}
	kx := float64(w) / baseW
	ky := float64(h) / baseH
	fx := func(v int) int { return int(math.Round(float64(v) * kx)) }
	fy := func(v int) int { return int(math.Round(float64(v) * ky)) }

	cfg.CategorySize = fx(cfg.CategorySize)
	cfg.TitleSize = fx(cfg.TitleSize)
	cfg.CategorySpacing = fx(cfg.CategorySpacing)
	cfg.TitleSpacing = fx(cfg.TitleSpacing)
	cfg.LetterSpacing = fx(cfg.LetterSpacing)
	cfg.StrokeWidth = fx(cfg.StrokeWidth)
	cfg.CategoryStrokeWidth = fx(cfg.CategoryStrokeWidth)
	cfg.TitleStrokeWidth = fx(cfg.TitleStrokeWidth)
	cfg.CategoryX = fx(cfg.CategoryX)
	cfg.TitleX = fx(cfg.TitleX)
	cfg.CategoryY = fy(cfg.CategoryY)
	cfg.TitleY = fy(cfg.TitleY)
	cfg.TitleBottom = fy(cfg.TitleBottom)
	cfg.CharX = fx(cfg.CharX)
	cfg.CharY = fy(cfg.CharY)
	cfg.CharScale = cfg.CharScale * kx

	scaleStyle := func(s TextStyle) TextStyle {
		s.Size = fx(s.Size)
		s.Spacing = fx(s.Spacing)
		s.StrokeWidth = fx(s.StrokeWidth)
		s.MaxWidth = fx(s.MaxWidth)
		s.ShadowDX = fx(s.ShadowDX)
		s.ShadowDY = fy(s.ShadowDY)
		s.ShadowBlur = fx(s.ShadowBlur)
		s.GlowRadius = fx(s.GlowRadius)
		return s
	}
	cfg.CategoryStyle = scaleStyle(cfg.CategoryStyle)
	cfg.TitleStyle = scaleStyle(cfg.TitleStyle)
	return cfg
}

// 随仓库分发的字体（SIL OFL 1.1，可自由传播）
const bundledFont = "NotoSerifSC-Black.ttf"

// 默认字体：若存在 fonts/default.txt，则用其中写的字体名（本地自备字体走这条路），
// 否则回退到随仓库分发的开源字体。
var (
	defaultFontOnce sync.Once
	defaultFontName string
)

func resolveDefaultFont() string {
	defaultFontOnce.Do(func() {
		defaultFontName = bundledFont
		b, err := os.ReadFile(filepath.Join(baseDir, "fonts", "default.txt"))
		if err != nil {
			return
		}
		n := filepath.Base(strings.TrimSpace(string(b)))
		if n != "" && fileExists(filepath.Join(baseDir, "fonts", n)) {
			defaultFontName = n
		}
	})
	return defaultFontName
}

// 不同字体的字面高度与基线偏移差别很大，字号和位置要跟着字体走，
// 否则换字体后文字会明显偏大或贴边。返回：分类字号、标题字号、分类 X/Y、标题中心 X、距底、两处字距。
func fontPreset(fontName string) (catSize, titleSize, catX, catY, titleX, titleBottom, catSp, titleSp int) {
	n := strings.ToLower(fontName)
	if strings.Contains(n, "weibei") || strings.Contains(n, "wanghan") {
		// 王汉宗魏碑：字面略小、字形外扩少
		return 242, 311, 210, 182, 919, 90, -12, -3
	}
	// 思源宋体 Black：字面饱满、下方留白多
	return 225, 295, 251, 215, 937, 78, -10, -2
}

// 默认配置（对齐本人常用版面：金 #FFDE01 + 16px 黑描边，分类紧排贴左上）
func defaultConfig() CoverConfig {
	font := resolveDefaultFont()
	catSize, titleSize, catX, catY, titleX, titleBottom, catSp, titleSp := fontPreset(font)
	return CoverConfig{
		Category:            "民间故事",
		Title:               "知县治无赖",
		CategoryFont:        font,
		TitleFont:           font,
		CategorySize:        catSize,
		TitleSize:           titleSize,
		CategoryColor:       "#FFDE01",
		TitleColor:          "#FFDE01",
		StrokeColor:         "#000000",
		StrokeWidth:         16,
		CategoryStroke:      "#000000",
		TitleStroke:         "#000000",
		CategoryStrokeWidth: 16,
		TitleStrokeWidth:    16,
		CategoryX:           catX,
		CategoryY:           catY,
		TitleX:              titleX,
		TitleY:              835,
		TitleBottom:         titleBottom,
		CategorySpacing:     catSp,
		TitleSpacing:        titleSp,
		AutoLayout:          true,
		CharX:               900,
		CharY:               40,
		CharScale:           0.5,
		Quality:             85,
		CategoryStyle: TextStyle{
			Size: catSize, Spacing: catSp, LineHeight: 1.2, Align: "left", Opacity: 1,
			Fill: "#FFDE01", Stroke: "#000000", StrokeWidth: 16, StrokePos: "outside",
			ShadowColor: "#000000", ShadowDX: 8, ShadowDY: 10, ShadowBlur: 16,
			GlowColor: "#FFB400", GlowRadius: 20, GradAngle: 0,
		},
		TitleStyle: TextStyle{
			Size: titleSize, Spacing: titleSp, LineHeight: 1.2, Align: "center", Opacity: 1,
			Fill: "#FFDE01", Stroke: "#000000", StrokeWidth: 16, StrokePos: "outside",
			ShadowColor: "#000000", ShadowDX: 10, ShadowDY: 12, ShadowBlur: 20,
			GlowColor: "#FFB400", GlowRadius: 20, GradAngle: 0,
		},
	}
}

// 解析 #RRGGBB 颜色
func parseHexColor(s string) color.RGBA {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return color.RGBA{255, 215, 0, 255}
	}
	r, e1 := strconv.ParseUint(s[0:2], 16, 8)
	g, e2 := strconv.ParseUint(s[2:4], 16, 8)
	b, e3 := strconv.ParseUint(s[4:6], 16, 8)
	if e1 != nil || e2 != nil || e3 != nil {
		return color.RGBA{255, 215, 0, 255}
	}
	return color.RGBA{uint8(r), uint8(g), uint8(b), 255}
}

// 字体缓存
type fontCache struct {
	faces map[string]font.Face
}

func newFontCache() *fontCache {
	return &fontCache{faces: make(map[string]font.Face)}
}

func (c *fontCache) get(path string, size int) (font.Face, error) {
	key := fmt.Sprintf("%s|%d", path, size)
	if face, ok := c.faces[key]; ok {
		return face, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	parsed, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{
		Size: float64(size), DPI: 72, Hinting: font.HintingNone,
	})
	if err != nil {
		return nil, err
	}
	c.faces[key] = face
	return face, nil
}

// 解码本地图片
func decodeLocalImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return stdpng.Decode(f)
	case ".webp":
		return webp.Decode(f)
	default:
		return jpeg.Decode(f)
	}
}

// 精确欧氏距离变换（一维，Felzenszwalb O(n)）
func edt1d(f, d []float64, v []int, z []float64, n int) {
	k := 0
	v[0] = 0
	z[0] = -1e20
	z[1] = 1e20
	for q := 1; q < n; q++ {
		var s float64
		for {
			p := v[k]
			s = ((f[q] + float64(q*q)) - (f[p] + float64(p*p))) / float64(2*(q-p))
			if s <= z[k] && k > 0 {
				k--
				continue
			}
			break
		}
		k++
		v[k] = q
		z[k] = s
		z[k+1] = 1e20
	}
	k = 0
	for q := 0; q < n; q++ {
		for z[k+1] < float64(q) {
			k++
		}
		p := v[k]
		d[q] = float64((q-p)*(q-p)) + f[p]
	}
}

// 二维精确欧氏距离变换：返回每个像素到最近前景像素的距离平方
func edt2d(binary []uint8, w, h int) []float64 {
	const inf = 1e20
	f := make([]float64, w*h)
	for i := 0; i < len(binary); i++ {
		if binary[i] != 0 {
			f[i] = 0
		} else {
			f[i] = inf
		}
	}
	line := make([]float64, maxInt(w, h))
	out := make([]float64, maxInt(w, h))
	v := make([]int, maxInt(w, h))
	z := make([]float64, maxInt(w, h)+2)

	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			line[y] = f[y*w+x]
		}
		edt1d(line[:h], out[:h], v[:h], z[:h+2], h)
		for y := 0; y < h; y++ {
			f[y*w+x] = out[y]
		}
	}
	for y := 0; y < h; y++ {
		row := f[y*w : y*w+w]
		copy(line[:w], row)
		edt1d(line[:w], out[:w], v[:w], z[:w+2], w)
		copy(row, out[:w])
	}
	return f
}

// 圆形膨胀（模拟 PIL stroke）：用距离变换实现，结果与逐像素邻域卷积一致，速度提升约两个数量级
func dilateMask(src *image.Alpha, radius int) *image.Alpha {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewAlpha(image.Rect(0, 0, w, h))
	if w == 0 || h == 0 {
		return dst
	}
	if radius <= 0 {
		for y := 0; y < h; y++ {
			copy(dst.Pix[y*dst.Stride:y*dst.Stride+w], src.Pix[y*src.Stride:y*src.Stride+w])
		}
		return dst
	}
	bin := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if src.Pix[y*src.Stride+x] != 0 {
				bin[y*w+x] = 1
			}
		}
	}
	dist := edt2d(bin, w, h)
	r2 := float64(radius * radius)
	for i, d := range dist {
		if d <= r2 {
			dst.Pix[(i/w)*dst.Stride+i%w] = 255
		}
	}
	return dst
}

// 自适应排版：以用户设置的字号为基准，字数过多时自动缩小防止溢出画布。
// maxTotal 为可用总宽度（基准 1920 宽时取 1600，留出两侧边距）。
func autoLayout(text string, baseSize, spacing, maxTotal int) (int, int) {
	n := utf8.RuneCountInString(text)
	if baseSize <= 0 {
		baseSize = 200
	}
	if maxTotal <= 0 {
		maxTotal = baseW * 5 / 6
	}
	size := baseSize
	if n*size > maxTotal {
		size = maxTotal / n
	}
	if size < 40 {
		size = 40
	}
	return size, spacing
}

// 用旧扁平字段兜底新版样式，保证老配置仍可渲染
func buildStyle(st TextStyle, font, fill, stroke string, size, spacing, strokeW int, align string) TextStyle {
	out := st
	if out.Font == "" {
		out.Font = font
	}
	out.Size = size
	out.Spacing = spacing
	if out.Fill == "" {
		out.Fill = fill
	}
	if out.Stroke == "" {
		out.Stroke = stroke
	}
	if out.StrokeWidth == 0 {
		out.StrokeWidth = strokeW
	}
	if out.Align == "" {
		out.Align = align
	}
	return out
}

func anchorForAlign(a string) float64 {
	switch a {
	case "center":
		return 0.5
	case "right":
		return 1
	}
	return 0
}

// 生成封面图
// 渲染是纯 CPU 密集操作，单用户场景下串行执行，顺带保护下面的缓存
var (
	renderMu     sync.Mutex
	bgCacheName  string
	bgCacheImg   *image.RGBA
	charCacheKey string
	charCacheImg *image.RGBA
)

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	return dst
}

func renderCover(cfg CoverConfig, baseDir string, fc *fontCache) (image.Image, error) {
	renderMu.Lock()
	defer renderMu.Unlock()

	// 画布尺寸：renderCover 按配置里的坐标原样绘制，
	// 需要从 1920×1080 基准换算到别的画幅时，由调用方先做 scaleConfig。
	canvasW, canvasH := cfg.dims()

	// 背景
	canvas := image.NewRGBA(image.Rect(0, 0, canvasW, canvasH))
	bgPath := filepath.Join(baseDir, "background", filepath.Base(cfg.Background))
	// 缓存键必须带尺寸：换画幅后同一张背景的缩放结果不同，共用缓存会错位
	bgKey := fmt.Sprintf("%s|%dx%d", cfg.Background, canvasW, canvasH)
	if cfg.Background != "" {
		if bgCacheName == bgKey && bgCacheImg != nil {
			copy(canvas.Pix, bgCacheImg.Pix)
		} else if src, err := decodeLocalImage(bgPath); err == nil {
			xdraw.CatmullRom.Scale(canvas, canvas.Bounds(), src, src.Bounds(), draw.Over, nil)
			bgCacheImg = cloneRGBA(canvas)
			bgCacheName = bgKey
		} else {
			draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.RGBA{240, 235, 225, 255}), image.Point{}, draw.Src)
		}
	} else {
		draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.RGBA{240, 235, 225, 255}), image.Point{}, draw.Src)
	}

	// 人物图叠加（按文件名 + 缩放比例缓存缩放结果）
	if cfg.Character != "" {
		charPath := filepath.Join(baseDir, "characters", filepath.Base(cfg.Character))
		key := fmt.Sprintf("%s|%d", cfg.Character, int(cfg.CharScale*1000))
		var scaled *image.RGBA
		if charCacheKey == key && charCacheImg != nil {
			scaled = charCacheImg
		} else if src, err := decodeLocalImage(charPath); err == nil {
			sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
			nw := int(float64(sw) * cfg.CharScale)
			nh := int(float64(sh) * cfg.CharScale)
			if nw > 0 && nh > 0 {
				scaled = image.NewRGBA(image.Rect(0, 0, nw, nh))
				xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), src, src.Bounds(), draw.Over, nil)
				charCacheImg = scaled
				charCacheKey = key
			}
		}
		if scaled != nil {
			rect := image.Rect(cfg.CharX, cfg.CharY, cfg.CharX+scaled.Bounds().Dx(), cfg.CharY+scaled.Bounds().Dy())
			draw.Draw(canvas, rect, scaled, image.Point{}, draw.Over)
		}
	}

	// 字体路径
	fontPath := ""
	if cfg.FontFile != "" {
		fontPath = filepath.Join(baseDir, "fonts", filepath.Base(cfg.FontFile))
	}
	if _, err := os.Stat(fontPath); err != nil {
		entries, _ := os.ReadDir(filepath.Join(baseDir, "fonts"))
		for _, e := range entries {
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext == ".ttf" || ext == ".otf" {
				fontPath = filepath.Join(baseDir, "fonts", e.Name())
				break
			}
		}
	}

	// 分类/标题字间距各自独立；两者都为 0 时回退到旧的共用字段
	catSpacingBase, titleSpacingBase := cfg.CategorySpacing, cfg.TitleSpacing
	catBaseSize, titleBaseSize := cfg.CategorySize, cfg.TitleSize
	if cfg.CategoryStyle.Size > 0 {
		catBaseSize = cfg.CategoryStyle.Size
	}
	if cfg.TitleStyle.Size > 0 {
		titleBaseSize = cfg.TitleStyle.Size
	}
	if cfg.CategoryStyle.Spacing != 0 {
		catSpacingBase = cfg.CategoryStyle.Spacing
	}
	if cfg.TitleStyle.Spacing != 0 {
		titleSpacingBase = cfg.TitleStyle.Spacing
	}
	if catSpacingBase == 0 && titleSpacingBase == 0 && cfg.LetterSpacing != 0 {
		catSpacingBase, titleSpacingBase = cfg.LetterSpacing, cfg.LetterSpacing
	}

	catSize, catSpacing := catBaseSize, catSpacingBase
	titleSize, titleSpacing := titleBaseSize, titleSpacingBase
	if cfg.AutoLayout {
		usable := canvasW * 5 / 6
		catSize, catSpacing = autoLayout(cfg.Category, catBaseSize, catSpacingBase, usable)
		titleSize, titleSpacing = autoLayout(cfg.Title, titleBaseSize, titleSpacingBase, usable)
	}

	strokeCatW := cfg.CategoryStrokeWidth
	strokeTitleW := cfg.TitleStrokeWidth
	// 兼容旧配置：新字段为空/0 时回退到共用字段
	strokeCat := cfg.CategoryStroke
	strokeTitle := cfg.TitleStroke
	if strokeCat == "" {
		strokeCat = cfg.StrokeColor
	}
	if strokeTitle == "" {
		strokeTitle = cfg.StrokeColor
	}
	if strokeCatW <= 0 {
		strokeCatW = cfg.StrokeWidth
	}
	if strokeTitleW <= 0 {
		strokeTitleW = cfg.StrokeWidth
	}
	// 标题距底部：据 titleBottom 定位文字块底边
	titleBaseY := cfg.TitleY
	if cfg.TitleBottom > 0 {
		titleBaseY = canvasH - cfg.TitleBottom
	} else {
		titleBaseY = cfg.TitleY + titleSize/2
	}

	catFontPath, titleFontPath := fontPath, fontPath
	if cfg.CategoryFont != "" {
		if p := filepath.Join(baseDir, "fonts", filepath.Base(cfg.CategoryFont)); fileExists(p) {
			catFontPath = p
		}
	}
	if cfg.TitleFont != "" {
		if p := filepath.Join(baseDir, "fonts", filepath.Base(cfg.TitleFont)); fileExists(p) {
			titleFontPath = p
		}
	}

	catStyle := buildStyle(cfg.CategoryStyle, cfg.CategoryFont, cfg.CategoryColor, cfg.CategoryStroke, catSize, catSpacing, strokeCatW, "left")
	titleStyle := buildStyle(cfg.TitleStyle, cfg.TitleFont, cfg.TitleColor, cfg.TitleStroke, titleSize, titleSpacing, strokeTitleW, "center")
	// 字体文件以样式里的为准
	if catFontPath != "" {
		catStyle.Font = filepath.Base(catFontPath)
	}
	if titleFontPath != "" {
		titleStyle.Font = filepath.Base(titleFontPath)
	}

	if err := drawStyledText(canvas, cfg.Category, catStyle, anchorForAlign(catStyle.Align), 0.5, cfg.CategoryX, cfg.CategoryY, fc, catFontPath); err != nil {
		return nil, err
	}
	if err := drawStyledText(canvas, cfg.Title, titleStyle, anchorForAlign(titleStyle.Align), 1, cfg.TitleX, titleBaseY, fc, titleFontPath); err != nil {
		return nil, err
	}
	return canvas, nil
}

// ---- 缺字检测 ----
// Go 的字体渲染遇到字库里没有的字形不会报错，直接画空白。
// 换字体（尤其是繁体字集）时容易出现「图看着正常、其实丢了两个字」，这里提前查一遍。

var (
	glyphMu    sync.Mutex
	glyphFonts = map[string]*sfnt.Font{}
)

// 解析字体并缓存，供缺字检查复用
func glyphFont(path string) *sfnt.Font {
	glyphMu.Lock()
	defer glyphMu.Unlock()
	if f, ok := glyphFonts[path]; ok {
		return f
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	parsed, err := opentype.Parse(data)
	if err != nil {
		return nil
	}
	glyphFonts[path] = parsed
	return parsed
}

// missingGlyphs 返回 text 中该字体缺失的字符（去重、保持出现顺序）
func missingGlyphs(text, fontPath string) []string {
	if strings.TrimSpace(text) == "" || fontPath == "" {
		return nil
	}
	f := glyphFont(fontPath)
	if f == nil {
		return nil
	}
	glyphMu.Lock()
	defer glyphMu.Unlock()

	var buf sfnt.Buffer
	var out []string
	seen := map[rune]bool{}
	for _, r := range text {
		if r == ' ' || r == '\n' || r == '\t' || r == '\u3000' {
			continue
		}
		if seen[r] {
			continue
		}
		seen[r] = true
		idx, err := f.GlyphIndex(&buf, r)
		if err != nil || idx == 0 {
			out = append(out, string(r))
		}
	}
	return out
}

// 按配置解析实际会用的字体文件：优先分类/标题字体，其次 FontFile，最后默认字体
func resolveFontPath(name, fallback, baseDir string) string {
	if name != "" {
		if p := filepath.Join(baseDir, "fonts", filepath.Base(name)); fileExists(p) {
			return p
		}
	}
	if fallback != "" {
		if p := filepath.Join(baseDir, "fonts", filepath.Base(fallback)); fileExists(p) {
			return p
		}
	}
	return filepath.Join(baseDir, "fonts", resolveDefaultFont())
}

// CheckConfigGlyphs 检查分类与标题在该配置下缺哪些字，返回去重后的字符列表
func CheckConfigGlyphs(cfg CoverConfig, baseDir string) []string {
	catFont := resolveFontPath(cfg.CategoryFont, cfg.FontFile, baseDir)
	titleFont := resolveFontPath(cfg.TitleFont, cfg.FontFile, baseDir)
	seen := map[string]bool{}
	var out []string
	for _, s := range append(missingGlyphs(cfg.Category, catFont), missingGlyphs(cfg.Title, titleFont)...) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// 编码 JPEG 并控制大小：在 [minQ, quality] 间二分搜索最高可用质量。// 细节多的图（人物 + 山水 + 描边字）即便质量 28 也有 270KB，所以下限放到 6，
// 否则会出现「界面写着 200KB、实际导出 270KB」的情况。
func encodeJPEG(img image.Image, quality int) ([]byte, error) {
	if quality <= 0 {
		quality = 85
	}
	if quality > 95 {
		quality = 95
	}
	const minQ = 6
	encode := func(q int) ([]byte, error) {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	// 快路径：请求质量本身就够小
	first, err := encode(quality)
	if err != nil {
		return nil, err
	}
	if len(first) <= maxJPEGSize {
		return first, nil
	}

	lo, hi := minQ, quality-1
	best := first
	bestQ := quality
	for i := 0; i < 9 && lo <= hi; i++ {
		mid := (lo + hi) / 2
		data, err := encode(mid)
		if err != nil {
			return nil, err
		}
		if len(data) <= maxJPEGSize {
			best, bestQ = data, mid
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	// 只有找到过合格质量才用；否则返回最小质量的结果（极端情况）
	if bestQ < quality {
		return best, nil
	}
	return first, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
