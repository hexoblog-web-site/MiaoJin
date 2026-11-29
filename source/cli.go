package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// ---------------- 控制台 ----------------
// 程序以 windowsgui 子系统编译，双击不会弹黑框；从命令行调用时
// 再把输出挂到父进程控制台上，这样批处理能看到进度。

var (
	modKernel32       = windows.NewLazySystemDLL("kernel32.dll")
	procAttachConsole = modKernel32.NewProc("AttachConsole")
	procGetStdHandle  = modKernel32.NewProc("GetStdHandle")
	procGetFileType   = modKernel32.NewProc("GetFileType")
)

func attachParentConsole() bool {
	const attachParentProcess = ^uintptr(0)
	// 已经重定向到管道/文件时不要抢输出，否则 `... | tee`、`> log.txt` 会丢内容
	if h, _, _ := procGetStdHandle.Call(uintptr(0xFFFFFFF5)); h != 0 {
		if t, _, _ := procGetFileType.Call(h); t != 0 {
			return false
		}
	}
	r, _, _ := procAttachConsole.Call(attachParentProcess)
	if r == 0 {
		return false
	}
	h, _, _ := procGetStdHandle.Call(uintptr(0xFFFFFFF5)) // STD_OUTPUT_HANDLE
	if h == 0 || h == ^uintptr(0) {
		return false
	}
	f := os.NewFile(h, "console")
	if f == nil {
		return false
	}
	os.Stdout = f
	os.Stderr = f
	log.SetOutput(f)
	return true
}

// ---------------- 参数 ----------------

// 清单里的一条：分类、标题，以及可选的指定素材
type batchItem struct {
	Category   string
	Title      string
	Background string
	Character  string
}

type cliOptions struct {
	BatchFile string
	OutDir    string
	Category  string
	Width     int
	Height    int
	Quality   int
	DryRun    bool
	Help      bool
}

func parseArgs(args []string) (cliOptions, error) {
	opt := cliOptions{OutDir: "", Quality: 0, Width: baseW, Height: baseH}
	for i := 0; i < len(args); i++ {
		a := args[i]
		var val string
		if k := strings.IndexAny(a, "="); k > 0 && strings.HasPrefix(a, "-") {
			val = a[k+1:]
			a = a[:k]
		}
		need := func() (string, error) {
			if val != "" {
				return val, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("参数 %s 缺少取值", a)
			}
			i++
			return args[i], nil
		}
		switch a {
		case "-batch", "--batch", "-b":
			v, err := need()
			if err != nil {
				return opt, err
			}
			opt.BatchFile = v
		case "-out", "--out", "-o":
			v, err := need()
			if err != nil {
				return opt, err
			}
			opt.OutDir = v
		case "-cat", "--cat", "-c":
			v, err := need()
			if err != nil {
				return opt, err
			}
			opt.Category = v
		case "-size", "--size", "-s":
			v, err := need()
			if err != nil {
				return opt, err
			}
			w, h, ok := parseSize(v)
			if !ok {
				return opt, fmt.Errorf("无法识别的尺寸 %q，示例：1920x1080 / 1080x1440", v)
			}
			opt.Width, opt.Height = w, h
		case "-q", "--quality":
			v, err := need()
			if err != nil {
				return opt, err
			}
			q, err := strconv.Atoi(v)
			if err != nil || q < 1 || q > 95 {
				return opt, fmt.Errorf("质量取值 1..95")
			}
			opt.Quality = q
		case "-dry", "--dry":
			opt.DryRun = true
		case "-h", "--help", "-help":
			opt.Help = true
		default:
			return opt, fmt.Errorf("未知参数 %s", a)
		}
	}
	return opt, nil
}

// ---------------- 清单解析 ----------------

var (
	reLeadingNo  = regexp.MustCompile(`^\s*\d+\s*[.、,，)）]?\s*`)
	reMultiSpace = regexp.MustCompile(`\s{2,}`)
)

// 支持三种写法：
//
//	聊斋故事：雪夜借书            → 分类：标题
//	聊斋故事|雪夜借书|bg1.jpg|001.png → 分类|标题|背景|人物（背景人物可留空）
//	雪夜借书                      → 只有标题，分类用 --cat
//
// 行首序号（01、1. 等）会被去掉；标题后跟两个以上空格的内容视为备注，丢弃。
func parseBatchLine(line string) (batchItem, bool) {
	s := strings.TrimSpace(line)
	if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, "//") {
		return batchItem{}, false
	}
	s = reLeadingNo.ReplaceAllString(s, "")

	// 管道分隔优先（可显式指定背景与人物）
	if strings.Contains(s, "|") {
		f := strings.Split(s, "|")
		item := batchItem{}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		if len(f) > 0 {
			item.Category = f[0]
		}
		if len(f) > 1 {
			item.Title = f[1]
		}
		if len(f) > 2 {
			item.Background = f[2]
		}
		if len(f) > 3 {
			item.Character = f[3]
		}
		if item.Category == "" && item.Title != "" {
			item.Category, item.Title = item.Title, item.Category
		}
		if item.Title == "" {
			return batchItem{}, false
		}
		return item, true
	}

	// 全角/半角冒号分隔分类与标题
	sep := -1
	for _, r := range []string{"：", ":"} {
		if k := strings.Index(s, r); k > 0 {
			sep = k
			break
		}
	}
	item := batchItem{}
	if sep > 0 {
		item.Category = strings.TrimSpace(s[:sep])
		item.Title = strings.TrimSpace(s[sep+len("："):])
	} else {
		item.Title = s
	}
	// 标题里的备注（两个以上空格之后）丢掉
	if loc := reMultiSpace.FindStringIndex(item.Title); loc != nil {
		item.Title = strings.TrimSpace(item.Title[:loc[0]])
	}
	item.Title = strings.TrimSpace(item.Title)
	if item.Title == "" {
		return batchItem{}, false
	}
	return item, true
}

func readBatchFile(path string) ([]batchItem, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var items []batchItem
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if it, ok := parseBatchLine(sc.Text()); ok {
			items = append(items, it)
		}
	}
	return items, sc.Err()
}

// ---------------- 主流程 ----------------

func sanitizeName(s string) string {
	s = strings.NewReplacer("\\", "_", "/", "_", ":", "_", "*", "_", "?", "_",
		`"`, "_", "<", "_", ">", "_", "|", "_", "\n", "_", "\r", "_").Replace(s)
	return strings.TrimSpace(s)
}

func usage() {
	fmt.Println(`描金 MiaoJin · 命令行批量出图

用法:
  miaojin.exe --batch 清单.txt [--out 输出目录] [--size 1920x1080] [--cat 默认分类] [--q 85]

参数:
  --batch, -b   清单文件，一行一条
  --out,   -o   输出目录，默认 covers
  --size,  -s   画幅：1920x1080(默认) / 1080x1440 / 1080x1920 / 1440x1920 / 1440x1440
  --cat,   -c   清单里没写分类时用的默认分类
  --q            JPEG 质量上限，默认 85（仍会自动压到 200KB 内）
  --dry         只解析清单，不出图

清单写法（# 开头为注释）:
  聊斋故事：雪夜借书              分类：标题
  聊斋故事|雪夜借书|bg1.jpg|001.png  分类|标题|背景|人物
  雪夜借书                        只有标题，分类取 --cat
  01  聊斋故事：雪夜借书  已写4000字  行首序号和标题后的备注会自动忽略

示例:
  miaojin.exe --batch 清单.txt --out covers --size 1080x1440`)
}

func runBatch(opt cliOptions) int {
	if opt.BatchFile == "" {
		fmt.Println("缺少 --batch 清单文件")
		usage()
		return 2
	}
	items, err := readBatchFile(opt.BatchFile)
	if err != nil {
		fmt.Println("读取清单失败:", err)
		return 1
	}
	if len(items) == 0 {
		fmt.Println("清单里没有可用条目")
		return 1
	}

	outDir := opt.OutDir
	if outDir == "" {
		outDir = filepath.Join(baseDir, "covers")
	} else if !filepath.IsAbs(outDir) {
		outDir = filepath.Join(baseDir, outDir)
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		fmt.Println("创建输出目录失败:", err)
		return 1
	}

	logPath := filepath.Join(outDir, "batch.log")
	logFile, _ := os.Create(logPath)
	if logFile != nil {
		defer logFile.Close()
	}
	// 控制台和日志分开写：io.MultiWriter 遇到一次写失败就会整体短路，
	// 在无控制台的环境下会连带把日志也吞掉
	say := func(format string, a ...any) {
		msg := fmt.Sprintf(format, a...)
		if logFile != nil {
			fmt.Fprintln(logFile, msg)
		}
		fmt.Fprintln(os.Stdout, msg)
	}

	say("描金批量出图  %d 条  %dx%d  输出 %s", len(items), opt.Width, opt.Height, outDir)
	start := time.Now()

	// 素材池
	bgs := assetNames("background")
	chs := assetNames("characters")
	if len(bgs) == 0 {
		say("⚠ background 目录没有背景图，将使用纯色底")
	}

	used := map[string]int{}
	okCount, failCount, warnCount := 0, 0, 0
	var missingAll []string

	for i, it := range items {
		cfg := defaultConfig()
		cfg.Width, cfg.Height = opt.Width, opt.Height
		if opt.Quality > 0 {
			cfg.Quality = opt.Quality
		}
		if it.Category != "" {
			cfg.Category = it.Category
		} else if opt.Category != "" {
			cfg.Category = opt.Category
		}
		cfg.Title = it.Title
		// 默认版面按 1920×1080 标定，换画幅时整体等比换算
		cfg = scaleConfig(cfg, opt.Width, opt.Height)
		cfg.Background = it.Background
		if cfg.Background == "" && len(bgs) > 0 {
			cfg.Background = bgs[i%len(bgs)]
		}
		cfg.Character = it.Character
		if cfg.Character == "" && len(chs) > 0 {
			cfg.Character = chs[(i*37+11)%len(chs)]
		}

		// 同名标题加序号，避免互相覆盖
		base := sanitizeName(cfg.Title)
		if base == "" {
			base = fmt.Sprintf("cover_%03d", i+1)
		}
		if n := used[base]; n > 0 {
			base = fmt.Sprintf("%s_%d", base, n+1)
		}
		used[base]++
		outPath := filepath.Join(outDir, base+".jpg")

		miss := CheckConfigGlyphs(cfg, baseDir)
		if len(miss) > 0 {
			warnCount++
			missingAll = append(missingAll, miss...)
			say("%02d  %-8s ⚠ 字库缺字: %s", i+1, cfg.Title, strings.Join(miss, " "))
		}

		if opt.DryRun {
			say("%02d  %-8s 分类=%s 背景=%s 人物=%s", i+1, cfg.Title, cfg.Category, cfg.Background, cfg.Character)
			continue
		}

		img, err := renderCover(cfg, baseDir, fc)
		if err != nil {
			failCount++
			say("%02d  %-8s ✗ 渲染失败: %v", i+1, cfg.Title, err)
			continue
		}
		data, err := encodeJPEG(img, cfg.Quality)
		if err != nil {
			failCount++
			say("%02d  %-8s ✗ 编码失败: %v", i+1, cfg.Title, err)
			continue
		}
		if err := os.WriteFile(outPath, data, 0644); err != nil {
			failCount++
			say("%02d  %-8s ✗ 写入失败: %v", i+1, cfg.Title, err)
			continue
		}
		okCount++
		say("%02d  %-8s ✓ %5.1f KB  %dx%d", i+1, cfg.Title, float64(len(data))/1024, opt.Width, opt.Height)
	}

	say("完成：成功 %d  失败 %d  缺字告警 %d  用时 %.1fs", okCount, failCount, warnCount, time.Since(start).Seconds())
	if len(missingAll) > 0 {
		seen := map[string]bool{}
		var uniq []string
		for _, m := range missingAll {
			if !seen[m] {
				seen[m] = true
				uniq = append(uniq, m)
			}
		}
		say("⚠ 当前字库缺这些字：%s（换字体或改标题）", strings.Join(uniq, " "))
	}
	if failCount > 0 {
		return 1
	}
	return 0
}

// 素材文件名（排序后返回，保证每次运行顺序一致）
func assetNames(sub string) []string {
	dir := filepath.Join(baseDir, sub)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".webp" {
			out = append(out, e.Name())
		}
	}
	sortStrings(out)
	return out
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// runCLI 处理命令行模式；返回 (退出码, 是否已接管)
func runCLI(args []string) (int, bool) {
	opt, err := parseArgs(args)
	if err != nil {
		attachParentConsole()
		fmt.Println("参数错误:", err)
		usage()
		return 2, true
	}
	if opt.Help {
		attachParentConsole()
		usage()
		return 0, true
	}
	if opt.BatchFile == "" {
		return 0, false // 没有批处理参数，走图形界面
	}
	if !attachParentConsole() {
		// 双击运行等场景拿不到控制台，至少别把日志丢了
		defer func() { time.Sleep(200 * time.Millisecond) }()
	}
	return runBatch(opt), true
}
