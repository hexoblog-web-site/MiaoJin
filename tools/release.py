import json
import os
import sys
import urllib.request

TOK = os.environ["GH_TOK"]
REPO = "hexoblog-web-site/MiaoJin"
TAG = "v0.1.0"
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
EXE = os.path.join(ROOT, "miaojin.exe")

BODY = """**描金 v0.1.0** —— 第一个公开版本。

给一张背景、一个人物、两行大字，三十秒出一张 1920×1080 的封面。

### 这个版本有什么

- **默认版面就是常用版面**：金黄 `#FFDE01` + 16px 墨边，分类紧排贴左上、标题居中贴底
- **排版引擎**：均衡折行、竖排、EDT 精确描边（16px 和 60px 一样均匀）、投影、发光、旋转倾斜
- **导出**：1920×1080 JPEG，二分搜索质量，稳定压在 200 KB 内
- **纯本地**：双击 exe 自动开浏览器，图片不出本机、不联网

### 怎么用

1. 下载 `miaojin.exe`，放到一个空文件夹
2. 在同级建 `background/`、`characters/`、`fonts/` 三个文件夹
3. 放素材进去（背景 jpg/png/webp，人物透明 png，字体 ttf/otf），双击 `miaojin.exe`
4. 左栏悬停选图 → 中间直接拖字 → 顶栏导出

> exe 没有签名，首次运行时 Windows SmartScreen 可能拦一下，点「更多信息 → 仍要运行」即可。

素材与字体不入库，说明见 [README](https://github.com/hexoblog-web-site/MiaoJin#素材与字体)。
"""


def api(method, url, data=None, raw=None, ctype="application/json"):
    if raw is not None:
        body = raw
    elif data is not None:
        body = json.dumps(data).encode()
    else:
        body = None
    req = urllib.request.Request(url, data=body, method=method)
    req.add_header("Authorization", "Bearer " + TOK)
    req.add_header("Accept", "application/vnd.github+json")
    req.add_header("Content-Type", ctype)
    req.add_header("User-Agent", "miaojin-release")
    with urllib.request.urlopen(req, timeout=120) as r:
        return json.loads(r.read().decode() or "{}")


# 1. 创建 release（tag 自动打到 main 最新提交）
rel = api("POST", "https://api.github.com/repos/%s/releases" % REPO, {
    "tag_name": TAG,
    "target_commitish": "main",
    "name": "描金 v0.1.0",
    "body": BODY,
    "draft": False,
    "prerelease": False,
})
print("release:", rel["html_url"], "id=", rel["id"])

# 2. 上传 exe
size = os.path.getsize(EXE)
print("uploading %s (%.1f MB) ..." % (os.path.basename(EXE), size / 1048576))
with open(EXE, "rb") as f:
    blob = f.read()
url = "https://uploads.github.com/repos/%s/releases/%d/assets?name=miaojin.exe" % (REPO, rel["id"])
asset = api("POST", url, raw=blob, ctype="application/octet-stream")
print("asset:", asset["name"], asset["size"], "downloads=%d" % asset["download_count"])
print("download:", asset["browser_download_url"])
