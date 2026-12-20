# DeziroCanvas

**DeziroCanvas** 是一款专为 PPT 演示与屏幕教学打造的纯原生桌面透明白板工具。项目基于 **Go + MyGo Native (`-tags mygo_nowebview`) + [deziro-ui v0.8.1](https://github.com/qiyuanhuakai/deziro-ui/tree/v0.8.1/packages/ui-native)** 构建，零 WebView 依赖，致力于在不更换普通鼠标的前提下，通过输入解耦、运动学滤波、虚拟笔锋建模与演示专属交互，带来流畅跟手的屏幕书写体验。

---

## 核心特性

- **真透明覆盖层、一键白板 / 透明背景切换、可点穿透模式与多屏跟随**：无边框、真透明（显式清空 MyGo 隐式根节点背景，Windows DirectComposition 预乘 Alpha 合成，未绘制像素严格 `A == 0`，浅色/深色主题与书写/穿透模式下均完整透出底层 PPT/浏览器/桌面）、始终置顶、隐藏任务栏，并以非激活工具窗口（`Panel`）模式运行；默认直接以**钢笔书写模式**启动（打开即可点击工具条并在底层页面上直接书写，亦支持 `--passthrough` 参数以穿透模式启动）。支持在悬浮工具条、手感设置中一键切换或按 `B` 键快速开关**白板 / 透明背景**（浅色主题下为柔和纸白 `#FAFAF8`，深色主题下自动同步为护眼哑光黑板 `#181A1F`，零重建静态笔迹缓冲，所有既有笔迹/手写体/激光笔/放大盒锚点与准星清晰叠绘于上方；切入穿透模式时自动恢复全透明避免遮挡底层桌面，从穿透模式点击白板按钮则自动切回书写模式）。进入**穿透模式**时，通过 MyGo 原生跨平台 `SetInputRegion` 将画布区域点击、拖拽与滚轮完全穿透至底层页面，**同时保留已有板书可见且悬浮工具条（及展开的设置/调色板面板）始终可悬停、可点击、可拖拽**，一键即可切回书写模式，永不锁死；通过全局热键切回书写时自动对齐鼠标所在的显示器（支持多屏不同 DPI 缩放）。
- **输入解耦——键盘落笔（Hold-to-Draw）与零跳变落笔降速（Sniper Button）**：支持左手按住 `Space` 或 `Z` 落笔、右手完全放松移动鼠标，消除“食指死按鼠标左键”带来的僵硬与微颤；键盘落笔期间默认启用**动态软件低 DPI 降速**（默认 `0.50×`，可在设置中调节 `0.40×–1.00×` 或开关），Windows 下抬笔时通过纯 Go Win32 `ClientToScreen` + `SetCursorPos` 将系统光标精确无缝对齐到虚拟笔尖位置（非 Windows 平台平滑消解偏移），彻底消除松键跳变；书写时隐藏系统箭头，仅以极简 GPU SDF 笔尖准星精准跟手，同时兼容传统鼠标左键落笔。
- **中文一笔连写 + 自动游丝（Chinese Cursive Ligature Mode）**：可在笔迹与手感设置中一键开启**连写模式**（默认关闭，不干扰英文与图形绘制）。内置 4 层纯 Go 零分配运动学状态机（延迟回溯 + 动态字高/25px 长度门控保护短钩与短提、120° 折返/停顿 + 弹道加速度脉冲检测、高低双阈值防抖滞回 + 3–4 帧平滑过渡、纯游丝永不硬断笔），高速提笔跳转自动回溯变为 `0.20×` 细度与 `0.25×` 透明度的行书游丝牵丝，动态层实时可视化、静态层变透明解析光栅烘焙与放大书写盒等比缩放（`1/倍率` 保留游丝分级）全链路一致，且开启时自动抑制停顿图形吸附避免误触。
- **精密触控板绝对坐标数位板模式（Precision Touchpad Tablet Mode）**：纯 Go 零 CGO 接入 Windows Raw Input HID 精密触控板（`0x0D/0x05`），将触控板 1:1 绝对坐标等比映射至**局部放大书写盒**（打开时优先，关闭时自动回退至主画布）或**整屏画布**，内置单指锁定与多指/手掌防误触过滤，可选落笔期间安全拦截系统鼠标移动（带 `80ms` 超时自动放行与退出/穿透自动暂停保护），让笔记本触控板秒变手写数位板。
- **拟真手写体 / 清晰打印体双风格速打（Handwriting & Print Text Quick-Type）**：按 `T` 或点击工具条 `T` 按钮进入文字速打模式，点击画布任意位置弹出原生中文 IME（Windows IMM32 拼音候选框跟随）内联输入框，支持在输入栏或手感设置中实时一键切换**手写体**与**打印体**并即时刷新画布预览。内置双款商用免费开源字体（均基于 **SIL OFL 1.1**）：**龙藏体（Long Cang）**提供 5 层确定性有机手写合成（行级基线波形起伏 + 逐字偏移、`-3.5°` 自然斜体 + 腕角漂移与 `±4.5°` 逐字倾角、独立 X/Y 比例微变、有机字距节奏与 3 谐波 2D 轮廓手颤微变，连写相同汉字亦笔笔各异），**Noto Sans SC（思源黑体静态版）**提供横平竖直、零抖动、零倾角的锐利打印体排版；两者均支持简体中文、ASCII/数字/标点及世界语全 12 个变音字母（`ĈĜĤĴŜŬ ĉĝĥĵŝŭ`），以 NonZero 绕数解析光栅渲染无穿插孔洞，按 `Enter` 直接落笔烘焙为矢量白板批注（支持撤销/重做与整笔橡皮擦一键擦除）。
- **弹簧-质量-阻尼物理模型（Spring-Mass-Damper）+ 65° 汉字折角保护**：采用 `4ms` 固定步长隐式欧拉物理阻尼模型模拟纸面阻尼惯性，消除慢速发粘与快速失控；当检测到方向夹角突变（`≥ 65°`）或顿笔低速时瞬间清零速度并锁定拐点，让汉字横折、竖钩保持锋利干脆。
- **1 帧瞬态运动预测（1-Frame Prediction）与抬笔自动美化（Post-Stroke Beautify）**：书写过程中在动态层追加 `12ms` 瞬态笔尖预测（不污染真实采样点），显著降低体感延迟；抬笔瞬间对未触发几何吸附的笔画执行保角 Douglas-Peucker + 向心 Catmull-Rom 悄悄美化（最大偏差严格 `≤ 1.5px`），消除微抖同时完整保留折角。
- **汉字优化的虚拟笔锋建模（`perfect-freehand`）**：默认笔宽调优为清爽自然的 `3.5px`、温和压感系数 `0.25`（可在设置中于 `0.0–0.8` 间调节）；对帧间隔 `dt` 做 `[4ms, 50ms]` 钳位、速度 EMA 平滑与半径单步变化限幅，并将钢笔宽度变化收窄至 `0.75×–1.15×`，彻底告别“糖葫芦”式粗细跳变；提供钢笔、荧光笔、激光笔与整笔橡皮擦。
- **物理 DPI 离屏静态层 + GPU 动态层双层管线**：静态层采用独立于图集的物理 DPI 离屏预乘 RGBA 解析光栅缓冲与持久化 `*ui.Bitmap`（抬笔 `O(1)` 增量烘焙，绝不闪退或丢笔迹），动态顶层仅实时渲染当前笔画与 1 帧预测预览，整屏板书依然流畅稳定。
- **可调倍率局部放大书写盒（Zoom Box）**：按 `Tab` 在屏幕底部呼出放大书写框，支持在放大盒顶栏或手感设置中实时调节放大倍率（`1.5×–4.0×`，默认 `2.5×`）与抬笔自动提交停顿时间（默认 `1.5s`，可调 `800ms–3000ms`），也可按 `Enter` 立即按 `1 / 倍率` 等比缩小落位到主画布指定锚点，并依据实际笔迹宽度紧凑右移，自然连贯书写下一字。
- **停顿几何吸附（Shape Snapping）**：笔画末端停顿 ≥ `450ms` 时自动检测线性度与闭合度，将手绘线条矫正为标准直线、箭头、矩形或椭圆，并针对短笔画与复杂汉字做防误触拦截。
- **演示激光笔**：抬笔 `1.5s` 后平滑淡出消失，适合临时圈注重点而不污染 PPT 版面。
- **100% `deziro-ui v0.8.1` 原生控件、平白 / 液态玻璃双原生材质主题、RGB 自定义取色器与多语言（i18n）**：悬浮工具条、调色板（含 R/G/B `0–255` 实时滑块与 `#RRGGBB` 预览）、手感配置 Popover、放大书写盒与内联速打输入框均统一采用 `deziro-ui v0.8.1`（`packages/ui-native`，零 `ui-presets` 依赖）原生控件与自动激活的桌面主题配方（自动应用开关、分段选择器、滑块、输入框与状态徽章配方）；默认使用 **平白（FlatWhite，`macos`）**，可在手感设置中实时无缝切换至 **液态玻璃（Liquid Glass，`liquid-glass`）**（直接驱动 `deziro-ui v0.8.1` 官方 `desktop.Backdrop` 毛玻璃材质与高光阴影），两者均完整支持浅色 / 深色 / 跟随系统配色模式；同时支持拖拽停靠边缘、书写时自动半透明淡化，以及 **简体中文 / English / Esperanto（世界语）** 实时无刷新语言切换。

---

## 快捷键一览

| 快捷键 | 功能说明 |
| :--- | :--- |
| `Alt+D` / `Ctrl+Shift+D` | 全局热键：在**穿透模式**与**书写模式**间切换（自动跟随当前鼠标所在屏幕） |
| 按住 `Space` 或 `Z` | **键盘落笔（Hold-to-Draw）**：按住书写、松开抬笔（可在手感设置中切换按键或开关） |
| 鼠标左键拖动 | 传统落笔方式（与键盘落笔兼容并存） |
| `B` | 切换 **白板 / 透明画布背景**（浅色主题自动同步纸白 `#FAFAF8`，深色主题自动同步哑光黑板 `#181A1F`） |
| `T` | 切换至**拟真手写体速打模式**（点击画布输入文字，`Enter` 落笔、`Shift+Enter` 换行、`Esc` 取消） |
| `Tab` | 打开 / 关闭 **局部放大书写盒（Zoom Box，默认 2.5×，支持 1.5×–4.0× 调节）** |
| `Enter`（放大盒内） | 立即将放大盒内的笔迹缩放提交至主画布（默认抬笔停顿 1.5s 也会自动提交，可在设置中调节） |
| `Ctrl+Z` | 撤销上一笔（Undo） |
| `Ctrl+Y` | 重做（Redo） |
| `Ctrl+Delete` | 一键清屏（Clear） |
| `Esc` | 关闭当前弹出面板或退出放大书写盒 |

---

## 架构概览

```text
DeziroCanvas/
├── cmd/deziro-canvas/       # 应用入口：MyGo 真透明覆盖窗口、SetInputRegion 可点穿透、全局热键、多屏对齐与 Win32 无跳变光标同步
├── internal/
│   ├── i18n/                # 三语国际化词条（简体中文 zh-CN / English en / Esperanto eo）
│   ├── ink/                 # 纯 Go 笔迹引擎（零 GUI 依赖）
│   │   ├── model.go         # 原始点、笔画/游丝分段/手写文本模型（NonZero/EvenOdd）、撤销/重做栈与激光笔淡出
│   │   ├── input.go         # 键盘落笔（Hold-to-Draw）、零跳变落笔降速（Sniper 0.50×）与光标同步状态机
│   │   ├── spring.go        # 弹簧-质量-阻尼物理滤波（4ms 固定子步 + 65° 汉字折角速度清零）
│   │   ├── predict.go       # 1 帧瞬态笔尖运动预测（12ms，不污染真实点列）
│   │   ├── beautify.go      # 抬笔自动美化（保角 Douglas-Peucker + 向心 Catmull-Rom，≤1.5px）
│   │   ├── ligature.go      # 4 层中文一笔连写运动学状态机（延迟回溯 + 动态长度门控 + 弹道加速度 + 滞回平滑游丝）
│   │   ├── filter.go        # 兼容保留的 One Euro Filter
│   │   ├── freehand.go      # 汉字调优变宽笔锋与变透明游丝多段轮廓生成（dt 钳位 + EMA 平滑 + 0.75×–1.15× 宽度范围）
│   │   └── snap.go          # 450ms 停顿几何吸附识别（直线/箭头/矩形/椭圆）
│   ├── handwrite/           # 双风格速打引擎（内嵌 Long Cang 手写体 + Noto Sans SC 静态打印体，均 SIL OFL 1.1）
│   ├── touchpad/            # 纯 Go Windows Raw Input HID 精密触控板绝对坐标数位板驱动与等比映射器
│   ├── canvas/              # 双层渲染与交互
│   │   ├── raster.go        # 物理 DPI 离屏预乘 RGBA 解析光栅化器（支持变透明游丝分段、NonZero / EvenOdd，无 MaskAtlas 限制）
│   │   ├── renderer.go      # Static Layer（持久化 Bitmap）+ Active Layer（实时游丝/预测预览、触控板绝对输入与 SDF 准星）
│   │   ├── surface.go       # deziro-ui v0.8.1 平白 / 液态玻璃悬浮卡片与官方 desktop.Backdrop 毛玻璃材质封装
│   │   ├── handwrite_input.go # 原生 IME 内联手写文本输入卡片与实时矢量手写预览
│   │   └── zoombox.go       # 可调倍率（1.5×–4.0×）、等比游丝阈值缩放与可调停顿（默认 1.5s）局部放大书写盒
│   └── ui/                  # 100% 基于 deziro-ui v0.8.1（MITNC-1.0）的原生界面层
│       ├── theme.go         # deziro-ui v0.8.1 平白 / 液态玻璃主题管理、自动桌面配方控件、透明根节点绑定与明暗/系统主题切换
│       ├── toolbar.go       # 可停靠悬浮工具条（实时交互区域跟踪）、RGB 自定义取色器与状态指示器
│       └── settings.go      # 笔迹/手感/连写模式/放大盒/手写字号/触控板数位板/多语言设置 Popover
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
- `--passthrough`：以鼠标穿透模式启动（默认直接以钢笔书写模式启动，方便首次打开即点即写）
- `--draw`：显式以钢笔书写模式启动（默认行为，保留向后兼容）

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

---

## 开源协议（License）与致谢

- **DeziroCanvas 源代码**：采用 **[MITNC-1.0](LICENSE)**（MIT + NO CLAUDE，`SPDX-License-Identifier: LicenseRef-MITNC-1.0`）协议开源，完整许可文本见根目录 [LICENSE](LICENSE)。第 2 条列出了对 Anthropic 及相关方的限制。
- **UI 控件与主题**：采用 [deziro-ui v0.8.1](https://github.com/qiyuanhuakai/deziro-ui/tree/v0.8.1/packages/ui-native)（`packages/ui-native`，双许可 `MITNC-1.0 OR GPL-3.0-only`，本项目依 `MITNC-1.0` 使用，无 `ui-presets` 依赖）原生控件及随附的 **平白（FlatWhite）**、**液态玻璃（Liquid Glass）** 主题；其他第三方 Go 依赖保留各自开源许可。
- **内置字体**：
  - 拟真手写体速打功能内嵌开源手写字体 **龙藏体（Long Cang）**（[googlefonts/longcang](https://github.com/googlefonts/longcang)），基于 **SIL Open Font License 1.1** 协议发布，完整许可文本见 [internal/handwrite/fonts/OFL.txt](internal/handwrite/fonts/OFL.txt)。
  - 清晰打印体速打功能内嵌开源无衬线静态字体 **Noto Sans SC（思源黑体简体中文）**（[notofonts/noto-cjk](https://github.com/notofonts/noto-cjk)），基于 **SIL Open Font License 1.1** 协议发布，完整许可文本见 [internal/handwrite/fonts/OFL-NotoSansSC.txt](internal/handwrite/fonts/OFL-NotoSansSC.txt)。
