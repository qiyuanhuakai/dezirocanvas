# DeziroCanvas

**DeziroCanvas** 是一款专为 PPT 演示与屏幕教学打造的纯原生桌面透明白板工具。项目基于 **Go + MyGo Native (`-tags mygo_nowebview`) + deziro-ui** 构建，零 WebView 依赖，致力于在不更换普通鼠标的前提下，通过输入解耦、运动学滤波、虚拟笔锋建模与演示专属交互，带来流畅跟手的屏幕书写体验。

---

## 核心特性

- **无感透明覆盖层与多屏跟随**：无边框、全透明、始终置顶、隐藏任务栏，并以非激活工具窗口（`Panel`）模式运行，切换状态与书写时不抢占 PowerPoint 焦点；默认启动为鼠标穿透模式，每次激活书写时自动对齐鼠标所在的显示器（支持多屏不同 DPI 缩放）。
- **输入解耦——键盘落笔（Hold-to-Draw）**：支持左手按住 `Space` 或 `Z` 落笔、右手完全放松移动鼠标，消除“食指死按鼠标左键”带来的僵硬与微颤；同时兼容传统鼠标左键落笔，并在滤波后的笔尖位置绘制极简准星。
- **One Euro Filter + 汉字折角保护**：纯 Go 实现自适应运动学滤波器（$f_c = f_{c,\min} + \beta |\dot{x}|$），慢速写字强防抖、快速拉线低延迟；当检测到顿笔低速或方向夹角突变时立即重置滤波惯性，避免汉字横折、竖钩糊成圆弧。
- **虚拟笔锋建模（`perfect-freehand`）**：基于瞬时速度反向映射笔画半径，结合起止笔锋自然衰减（Taper）与切线法线偏移生成闭合矢量多边形；提供钢笔、荧光笔、激光笔与整笔橡皮擦。
- **GPU 双层渲染管线**：静态离屏画布（`Static Layer`，`ui.Canvas`）缓存已固化笔迹，动态顶层画布（`Active Layer`，`ui.Box().Draw`）仅实时光栅化当前笔画，抬笔瞬间烘焙至底层并压入撤销栈，整屏板书依然保持高帧率。
- **2.5× 局部放大书写盒（Zoom Box）**：在屏幕底部呼出放大书写框，以 2.5 倍舒适幅度写小字；抬笔停顿 `600ms` 或按 `Enter` 自动按 `1 / 2.5` 等比缩小落位到主画布指定锚点，并自动右移准备书写下一个词。
- **停顿几何吸附（Shape Snapping）**：笔画末端停顿 ≥ `300ms` 时自动检测线性度与闭合度，将手绘线条矫正为标准直线、箭头、矩形或椭圆，并针对短笔画与复杂汉字做防误触拦截。
- **演示激光笔**：抬笔 `1.5s` 后平滑淡出消失，适合临时圈注重点而不污染 PPT 版面。
- **100% `deziro-ui` 原生主题控件**：悬浮工具条、快捷色盘、手感配置 Popover 与放大盒均使用 `deziro-ui` 主题控件，支持拖拽停靠边缘、书写时自动半透明淡化，以及浅色 / 深色 / 跟随系统主题切换。

---

## 快捷键一览

| 快捷键 | 功能说明 |
| :--- | :--- |
| `Alt+D` / `Ctrl+Shift+D` | 全局热键：在**穿透模式**与**书写模式**间切换（自动跟随当前鼠标所在屏幕） |
| 按住 `Space` 或 `Z` | **键盘落笔（Hold-to-Draw）**：按住书写、松开抬笔（可在手感设置中切换按键或开关） |
| 鼠标左键拖动 | 传统落笔方式（与键盘落笔兼容并存） |
| `Tab` | 打开 / 关闭 **2.5× 局部放大书写盒（Zoom Box）** |
| `Enter`（放大盒内） | 立即将放大盒内的笔迹缩放提交至主画布（默认抬笔停顿 600ms 也会自动提交） |
| `Ctrl+Z` | 撤销上一笔（Undo） |
| `Ctrl+Y` | 重做（Redo） |
| `Ctrl+Delete` | 一键清屏（Clear） |
| `Esc` | 关闭当前弹出面板或退出放大书写盒 |

---

## 架构概览

```text
DeziroCanvas/
├── cmd/deziro-canvas/       # 应用入口：MyGo 透明覆盖窗口、全局热键、多屏对齐与模块装配
├── internal/
│   ├── ink/                 # 纯 Go 笔迹引擎（零 GUI 依赖）
│   │   ├── model.go         # 原始点、笔画样式、撤销/重做栈、整笔擦除与激光笔淡出
│   │   ├── input.go         # 键盘落笔（Hold-to-Draw）输入解耦状态机
│   │   ├── filter.go        # One Euro Filter 与汉字折角保护
│   │   ├── freehand.go      # perfect-freehand 变宽笔锋与几何形状轮廓生成
│   │   └── snap.go          # 300ms 停顿几何吸附识别（直线/箭头/矩形/椭圆）
│   ├── canvas/              # GPU 双层渲染与交互
│   │   ├── renderer.go      # Static Layer (ui.Canvas) + Active Layer (ui.Box().Draw)
│   │   └── zoombox.go       # 2.5× 局部放大书写盒与自动回填锚点
│   └── ui/                  # 100% 基于 deziro-ui 的原生界面层
│       ├── theme.go         # deziro-ui 主题上下文与明暗/系统主题切换
│       ├── toolbar.go       # 可停靠、自动淡化的悬浮工具条与状态指示器
│       └── settings.go      # 粗细/防抖滑块与键盘落笔/几何吸附设置 Popover
├── .github/workflows/       # CI 验证与跨平台自动发布工作流
└── go.mod
```

---

## 本地构建与运行

### 环境要求

- **Go 1.27.5+**（或支持 `GOTOOLCHAIN=auto` 自动拉取对应工具链的 Go）
- **构建标签**：所有构建与测试统一使用 `-tags mygo_nowebview`（纯原生渲染，零 WebView2 / WebKitGTK 依赖）
- **运行时依赖**：
  - **Windows**：Windows 10 / 11（Direct3D 11），无需额外依赖
  - **macOS**：macOS 14+（Metal / AppKit）
  - **Linux**：GTK 4（`libgtk-4-1`）与图形会话（X11 / Wayland）

### 常用命令

```sh
# 静态检查
go vet -tags mygo_nowebview ./...

# 运行全量竞态测试
go test -race -count=1 -tags mygo_nowebview ./...

# 开发构建并运行
go build -tags mygo_nowebview -o deziro-canvas ./cmd/deziro-canvas
```

Windows 发布构建建议附加 `-H=windowsgui` 隐藏控制台窗口：

```powershell
go build -tags mygo_nowebview -trimpath -ldflags "-s -w -H=windowsgui" -o deziro-canvas.exe ./cmd/deziro-canvas
```

常用命令行参数：

- `--version`：打印当前版本号并退出
- `--draw`：启动时直接进入钢笔书写模式（默认以鼠标穿透模式启动）

---

## 发布与下载

预编译二进制包通过 GitHub Actions（[.github/workflows/release.yml](.github/workflows/release.yml)）在推送 `v*` 标签时自动完成测试、跨平台构建、SHA-256 校验清单生成与发布。

- 发布页面：[GitHub Releases](https://github.com/qiyuanhuakai/dezirocanvas/releases)
- 支持平台：
  - Windows：`amd64` / `arm64`（`.zip`）
  - macOS：`arm64` / `amd64`（`.tar.gz`）
  - Linux：`amd64` / `arm64`（`.tar.gz`）
- 每个版本均附带 `SHA256SUMS.txt`，可在下载后执行校验：

```sh
sha256sum -c SHA256SUMS.txt --ignore-missing
```
