package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	stdpng "image/png"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/sys/windows"
)

//go:embed index.html
var indexFS embed.FS

var (
	baseDir string
	fc      = newFontCache()
)

func main() {
	windows.SetConsoleOutputCP(65001)

	// 命令行批量模式：带 --batch 时不出界面，直接出图
	if len(os.Args) > 1 {
		if code, handled := runCLI(os.Args[1:]); handled {
			os.Exit(code)
		}
	}

	exe, err := os.Executable()
	if err != nil {
		fmt.Println("获取程序路径失败:", err)
		return
	}
	baseDir = filepath.Dir(exe)

	// 找一个可用端口
	port := 19876
	for {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			ln.Close()
			break
		}
		port++
		if port > 19900 {
			fmt.Println("无法找到可用端口")
			return
		}
	}
	addr := fmt.Sprintf("http://127.0.0.1:%d", port)

	mux := http.NewServeMux()
	mux.HandleFunc("/", handleIndex)
	mux.HandleFunc("/api/assets", handleAssets)
	mux.HandleFunc("/api/preview", handlePreview)
	mux.HandleFunc("/api/save", handleSave)
	mux.HandleFunc("/api/quit", handleQuit)
	mux.HandleFunc("/background/", handleBackground)
	mux.HandleFunc("/characters/", handleCharacters)
	mux.HandleFunc("/thumb/background/", handleThumb("background"))
	mux.HandleFunc("/thumb/characters/", handleThumb("characters"))
	mux.HandleFunc("/preview.jpg", handlePreviewImage)

	fmt.Println("封面制作工具已启动")
	fmt.Printf("浏览器地址: %s\n", addr)
	fmt.Println("关闭此窗口即可退出程序")

	go func() {
		time.Sleep(400 * time.Millisecond)
		openBrowser(addr)
	}()

	server := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", port), Handler: mux}
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Println("服务异常:", err)
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Start()
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(indexFS, "index.html")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(data)
}

// 允许的文件扩展名
func isImageFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp"
}

func listFiles(subDir string) []string {
	dir := filepath.Join(baseDir, subDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []string{}
	}
	names := []string{}
	for _, e := range entries {
		if e.IsDir() || !isImageFile(e.Name()) {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

func handleAssets(w http.ResponseWriter, r *http.Request) {
	assets := map[string]interface{}{
		"backgrounds": listFiles("background"),
		"characters":  listFiles("characters"),
		"fonts":       listFonts(),
		"default":     defaultConfig(),
		"presets":     fontPresets(),
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(assets)
}

func listFonts() []string {
	dir := filepath.Join(baseDir, "fonts")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []string{}
	}
	names := []string{}
	for _, e := range entries {
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".ttf" || ext == ".otf" || ext == ".ttc" {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	// 默认字体排在最前，界面上打开即是它
	def := resolveDefaultFont()
	for i, n := range names {
		if n == def && i > 0 {
			names[0], names[i] = names[i], names[0]
			break
		}
	}
	return names
}

// fontPresets 返回每个字体对应的版面预设（字号、字距、位置）。
// 前端在切换字体时用它同步调整，避免换字体后文字偏大或贴边。
func fontPresets() map[string]map[string]int {
	out := map[string]map[string]int{}
	for _, n := range listFonts() {
		catSize, titleSize, catX, catY, titleX, titleBottom, catSp, titleSp := fontPreset(n)
		out[n] = map[string]int{
			"catSize": catSize, "titleSize": titleSize,
			"catX": catX, "catY": catY, "titleX": titleX, "titleBottom": titleBottom,
			"catSp": catSp, "titleSp": titleSp,
		}
	}
	return out
}

// 安全取子目录文件，防目录穿越
func serveAsset(w http.ResponseWriter, r *http.Request, subDir string) {
	name := filepath.Base(strings.TrimPrefix(r.URL.Path, "/"+subDir+"/"))
	if !isImageFile(name) {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(baseDir, subDir, name)
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, path)
}

func handleBackground(w http.ResponseWriter, r *http.Request) {
	serveAsset(w, r, "background")
}
func handleCharacters(w http.ResponseWriter, r *http.Request) {
	serveAsset(w, r, "characters")
}

// 缩略图缓存：列表里只显示一两百像素，没必要把 1920×1080 的原图全塞给浏览器
var (
	thumbMu    sync.Mutex
	thumbCache = map[string][]byte{}
)

func thumbContentType(name string) string {
	if strings.EqualFold(filepath.Ext(name), ".png") {
		return "image/png"
	}
	return "image/jpeg"
}

func handleThumb(subDir string) http.HandlerFunc {
	prefix := "/thumb/" + subDir + "/"
	return func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(strings.TrimPrefix(r.URL.Path, prefix))
		if !isImageFile(name) {
			http.NotFound(w, r)
			return
		}
		width := 220
		if q := r.URL.Query().Get("w"); q != "" {
			if v, err := strconv.Atoi(q); err == nil && v >= 40 && v <= 900 {
				width = v
			}
		}
		key := subDir + "|" + name + "|" + strconv.Itoa(width)

		thumbMu.Lock()
		data, hit := thumbCache[key]
		thumbMu.Unlock()
		if hit {
			w.Header().Set("Content-Type", thumbContentType(name))
			w.Header().Set("Cache-Control", "public, max-age=86400")
			w.Write(data)
			return
		}

		path := filepath.Join(baseDir, subDir, name)
		src, err := decodeLocalImage(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
		nw, nh := width, sh*width/sw
		if nw < 1 {
			nw = 1
		}
		if nh < 1 {
			nh = 1
		}
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)

		var buf bytes.Buffer
		if thumbContentType(name) == "image/png" {
			stdpng.Encode(&buf, dst)
		} else {
			jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 82})
		}
		data = buf.Bytes()

		thumbMu.Lock()
		if len(thumbCache) > 800 {
			thumbCache = map[string][]byte{}
		}
		thumbCache[key] = data
		thumbMu.Unlock()

		w.Header().Set("Content-Type", thumbContentType(name))
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write(data)
	}
}

// 最新预览图缓存
var latestPreview []byte

func decodeConfig(r *http.Request) (CoverConfig, error) {
	cfg := defaultConfig()
	err := json.NewDecoder(r.Body).Decode(&cfg)
	return cfg, err
}

func handlePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	cfg, err := decodeConfig(r)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	img, err := renderCover(cfg, baseDir, fc)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	data, err := encodeJPEG(img, cfg.Quality)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	latestPreview = data
	missing := CheckConfigGlyphs(cfg, baseDir)
	if missing == nil {
		missing = []string{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "size": len(data), "missing": missing,
	})
}

func handlePreviewImage(w http.ResponseWriter, r *http.Request) {
	if latestPreview == nil {
		cfg := defaultConfig()
		if len(listFiles("background")) > 0 {
			cfg.Background = listFiles("background")[0]
		}
		img, err := renderCover(cfg, baseDir, fc)
		if err == nil {
			latestPreview, _ = encodeJPEG(img, cfg.Quality)
		}
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(latestPreview)
}

func handleSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	cfg, err := decodeConfig(r)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	img, err := renderCover(cfg, baseDir, fc)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	outDir := filepath.Join(baseDir, "covers")
	os.MkdirAll(outDir, 0755)
	name := cfg.Title
	name = strings.NewReplacer("\\", "_", "/", "_", ":", "_", "*", "_", "?", "_", `"`, "_", "<", "_", ">", "_", "|", "_").Replace(name)
	if name == "" {
		name = fmt.Sprintf("cover_%d", time.Now().Unix())
	}
	outPath := filepath.Join(outDir, name+".jpg")
	data, err := encodeJPEG(img, cfg.Quality)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := os.WriteFile(outPath, data, 0644); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	latestPreview = data
	missing := CheckConfigGlyphs(cfg, baseDir)
	if missing == nil {
		missing = []string{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "path": outPath, "size": len(data), "missing": missing,
	})
}

func handleQuit(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"ok":true}`))
	go func() {
		time.Sleep(300 * time.Millisecond)
		os.Exit(0)
	}()
}
