<img src="assets/canvas.png" width="76" height="76" alt="DeziroCanvas">

# DeziroCanvas

一块用普通鼠标就能写字的透明白板。直接在幻灯片或网页上做批注，按 `B` 切到白板，按 `Alt+D` 把鼠标交还给底下的窗口。悬浮工具条仍可点击。

[下载 v0.1.2 稳定版](https://github.com/qiyuanhuakai/dezirocanvas/releases/tag/v0.1.2) · [Windows x64](https://github.com/qiyuanhuakai/dezirocanvas/releases/download/v0.1.2/deziro-canvas_0.1.2_windows_amd64.zip) · [试写指南](docs/continuous-writing.md)

## 左键只按一次，写个“三”

1. 按 `C` 开启**连续书写**，或点调色板旁的连写图标。工具条下方的**看示范**会演示鼠标怎么走。
2. 按住左键，从左往右写第一横，直接移到下一横的起点，继续写。第三横写完才松手。中间不用等，也不用换键。
3. 松手后，程序会尝试隐藏两条回移线。**多了一条线，就右键点线。少了一笔，就右键点缺口。** 移到笔迹附近时，橙色减号预览要断开的段，绿色加号预览要接回的段。

如果线条挤在一起，可以按住右键从多余线的起点拖到终点。想先保留全部笔迹，选**手动分笔**。按 `Backspace` 或点**整笔接回**可恢复最后一次按住左键写下的完整路线。改线也可以撤销。

![同一组合成轨迹在普通画笔、自动分笔和放大盒中的实际渲染](docs/continuous-demo.png)

上图回放了“永”“我”“桃花”。回移很短或与笔钩同向时仍可能分错，例如“桃”右边的两笔还连着。程序始终保留原始路径，画公式或图形时可按 `C` 退出连续书写。

整个分笔过程在本地完成。解压时保留 `hanzi` 文件夹，程序可以参考 9,574 个汉字的笔顺，画面上仍是自己的笔迹。[了解手写模型、笔顺数据与测试边界](docs/handwriting-models.md)。

## 放大盒和书写带

按 `Tab` 打开放大盒，在主画布单击选择落字位置。默认倍率为 2.5×，可调到 1.5×–4×。预览和提交使用同一份文档坐标、笔宽、压感和笔锋。改倍率时已写的字保持原大小。

| 选择 | 什么时候提交 |
| --- | --- |
| 停顿提交 | 默认抬笔 1.5 秒后提交。继续书写会重新计时。 |
| 连续书写带 | 写到右侧色带并松开左键，等左侧色带亮起，再从左侧落笔。上一组会自动提交并向右推进，接近屏幕边缘时换行。停顿或持续按住左键回移都不会切开当前字。 |
| 手动提交 | 写完按 `Enter`，不用控制每笔之间的停顿。 |

`Enter` 在三种模式下都能立即提交。再次按 `Tab` 会提交并关闭，`Esc` 会放弃未提交内容并关闭。写到一半想改一笔时，`Ctrl+Z` 先撤销放大盒里的操作。提交后，整组可以一次撤销。

## 手感与输入

- 默认开启普通画笔。**笔迹稳定度**设为零会跳过稳定、弹簧和抬笔拟合。预测仅短暂显示在预览末端，抬笔不会保存预测点。弹簧、旧版行书游丝和停顿图形规整默认关闭。
- 默认笔宽 3.5 DIP，虚拟压感强度 0.25。速度按文档坐标计算，倍率不会改变同一条文档轨迹的压感。起收笔在短笔画中会缩短。
- 按住 `Space` 或配置的 `Z` 可以用键盘落笔。键盘降速默认 0.5×，调整增益从下一次落笔生效。仅用鼠标也可以完整书写。
- Windows 可在设置中开启**鼠标原始输入（实验）**。从每计数 0.50 DIP 开始调节，笔尖走得太远就减小增益。落笔时按住 `X` 可以挪回鼠标，放开后从原笔尖接着写。收不到相对位移时自动使用普通指针坐标。精密触控板的绝对坐标模式单独配置。
- `R` 只对最近一笔或最近一组连写中的轻微弯曲横竖作小幅整理，保留两端和原本的斜度。再按一次还原。需要标准直线、箭头、矩形或椭圆时，可在设置中启用停顿图形规整，普通画笔末端停顿约 450 毫秒即可尝试吸附。
- 想用键盘输入时，按 `T` 切换文字速打。可选龙藏体或 Noto Sans SC 打印体，支持中文输入法。另有荧光笔、激光笔、整笔橡皮擦、RGB 取色器、浅深色与两套材质主题。主界面支持简体中文、英语和世界语。

## 用自己的鼠标试写

在程序目录运行 `deziro-canvas.exe --practice`。Windows 压缩包也可以直接双击 `practice.cmd`。独立试写窗口用同样的固定笔宽比较普通鼠标和连续书写，每组各六题。完成后可以复制用时、按下次数、重写、撤销与改线、自评可辨和跟手感的表格。试写窗口使用简体中文。程序不会自动把笔迹或统计结果写入磁盘。

## 快捷键

| 操作 | 功能 |
| --- | --- |
| `Alt+D` / `Ctrl+Shift+D` | 全局切换穿透和书写，跟随鼠标所在屏幕 |
| `C` | 启用或退出连续书写，启用时自动选择画笔 |
| 鼠标左键 / `Space` 或 `Z` | 按住书写，松开抬笔 |
| 右键单击 / `Shift` + 左键单击 | 在连续书写中，点线断开，点缺口接回 |
| 右键拖动 | 指定同一次连写中要断开的两端 |
| `Backspace` | 接回最近一次连写中的所有缺口 |
| `R` | 整理最近一次书写的横竖或还原 |
| 按住 `X` | 原始鼠标输入期间暂时固定笔尖 |
| `B` | 切换白板和透明背景 |
| `T` | 文字速打，`Enter` 确认，`Shift+Enter` 换行，`Esc` 取消 |
| `Tab` | 开启放大盒，或提交并关闭 |
| `Enter` / `Esc` | 在放大盒内立即提交 / 放弃并关闭 |
| `Ctrl+Z` / `Ctrl+Y` 或 `Ctrl+Shift+Z` | 撤销 / 重做 |
| `Ctrl+Delete` | 清屏，包括放大盒未提交的笔迹 |

## 架构概览

```text
DeziroCanvas/
├── cmd/deziro-canvas/       # 应用入口：MyGo 真透明覆盖窗口、SetInputRegion 可点穿透、全局热键、多屏对齐与 Win32 无跳变光标同步
├── assets/                  # 应用图标与 SVG 源文件
├── hanzi/                   # 可选的汉字笔顺参考数据及独立许可
├── internal/
│   ├── i18n/                # 三语国际化词条（简体中文 zh-CN / English en / Esperanto eo）
│   ├── ink/                 # 纯 Go 笔迹引擎（零 GUI 依赖）
│   │   ├── model.go         # 原始点、笔画/游丝分段/手写文本模型（NonZero/EvenOdd）、撤销/重做栈与激光笔淡出
│   │   ├── input.go         # 视图原始采样、文档目标、键鼠落笔与光标同步
│   │   ├── mouse.go         # 相对位移、增益锁定、离合与普通指针回退
│   │   ├── pressure.go      # 原始目标的文档速度与虚拟压感
│   │   ├── reconstruct.go   # 自适应预览、端点保护与抬笔重建
│   │   ├── continuous.go    # 从一次长按中推断换笔
│   │   ├── sequence.go      # 横竖交叉、平行笔画与整条轨迹的分笔选择
│   │   ├── lift_features.go # 内置本地分笔模型
│   │   ├── reference.go     # 可选的笔顺参考与对齐
│   │   ├── correction.go    # 右键选线、接回和撤销
│   │   ├── transfers.go     # 分段轮廓和回移预览
│   │   ├── structure.go     # 主动触发的横竖整理
│   │   ├── spring.go        # 弹簧-质量-阻尼物理滤波（4ms 固定子步 + 65° 汉字折角速度清零）
│   │   ├── predict.go       # 1 帧瞬态笔尖运动预测（12ms，不污染真实点列）
│   │   ├── beautify.go      # 抬笔自动美化（保角 Douglas-Peucker + 向心 Catmull-Rom，≤1.5px）
│   │   ├── ligature.go      # 4 层中文一笔连写运动学状态机（延迟回溯 + 动态长度门控 + 弹道加速度 + 滞回平滑游丝）
│   │   ├── filter.go        # 兼容保留的 One Euro Filter
│   │   ├── freehand.go      # 汉字调优变宽笔锋与变透明游丝多段轮廓生成（dt 钳位 + EMA 平滑 + 0.75×–1.15× 宽度范围）
│   │   └── snap.go          # 450ms 停顿几何吸附识别（直线/箭头/矩形/椭圆）
│   ├── handwrite/           # 双风格速打引擎（内嵌 Long Cang 手写体 + Noto Sans SC 静态打印体，均 SIL OFL 1.1）
│   ├── touchpad/            # 纯 Go Windows Raw Input HID 精密触控板绝对坐标数位板驱动与等比映射器
│   ├── practice/            # 本地试写对照窗口、计时和统计表
│   ├── canvas/              # 双层渲染与交互
│   │   ├── raster.go        # 物理 DPI 离屏预乘 RGBA 解析光栅化器（支持变透明游丝分段、NonZero / EvenOdd，无 MaskAtlas 限制）
│   │   ├── renderer.go      # Static Layer（持久化 Bitmap）+ Active Layer（实时游丝/预测预览、触控板绝对输入与 SDF 准星）
│   │   ├── surface.go       # deziro-ui v0.10.2 平白 / 液态玻璃悬浮卡片与官方 desktop.Backdrop 毛玻璃材质封装
│   │   ├── handwrite_input.go # 原生 IME 内联手写文本输入卡片与实时矢量手写预览
│   │   ├── strip.go         # 书写带换组和提交方式
│   │   ├── pad_history.go   # 放大盒内逐笔撤销和重做
│   │   └── zoombox.go       # 放大盒视图投影、锚点和批量提交
│   └── ui/                  # 100% 基于 deziro-ui v0.10.2（MITNC-1.0）的原生界面层
│       ├── theme.go         # deziro-ui v0.10.2 平白 / 液态玻璃主题管理、自动桌面配方控件、透明根节点绑定与明暗/系统主题切换
│       ├── toolbar.go       # 可停靠悬浮工具条（实时交互区域跟踪）、RGB 自定义取色器与状态指示器
│       └── settings.go      # 笔迹/手感/连写模式/放大盒/手写字号/触控板数位板/多语言设置 Popover
├── .github/workflows/       # CI 验证、跨平台构建与来源证明
└── go.mod
```

---

## 本地构建与运行

项目基于 Go、MyGo Native 和 [deziro-ui v0.10.2](https://github.com/qiyuanhuakai/deziro-ui/tree/v0.10.2/packages/ui-native)，构建标签 `mygo_nowebview` 会关闭 WebView 依赖。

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
go test -race -p 2 -count=1 -tags mygo_nowebview ./...

# 开发构建并运行
go build -tags mygo_nowebview -o deziro-canvas ./cmd/deziro-canvas
```

要启用笔顺参考，请将 `hanzi` 文件夹放在可执行文件旁。直接在项目根目录构建即可。缺少该目录时仍可使用内置模型。图标以 [SVG](assets/canvas.svg) 为源文件，安装 resvg 0.51.0 后运行 `go generate ./assets` 可更新 PNG、ICO、ICNS 和 Windows 资源。仅编译应用时无需生成图标或训练模型。

Windows 发布构建可附加 `-H=windowsgui` 隐藏控制台窗口。

```powershell
go build -tags mygo_nowebview -trimpath -ldflags "-s -w -H=windowsgui" -o deziro-canvas.exe ./cmd/deziro-canvas
.\deziro-canvas.exe --practice
```

程序默认以画笔模式启动。`--passthrough` 以穿透模式启动，`--draw` 显式指定画笔模式，`--practice` 进入独立试写窗口，`--version` 打印版本号后退出。

---

## 发布与下载

在 [GitHub Releases](https://github.com/qiyuanhuakai/dezirocanvas/releases/latest) 下载对应系统的压缩包并完整解压。Windows 使用 `.zip`，macOS 和 Linux 使用 `.tar.gz`。Intel 和 AMD 电脑选 `amd64`，Apple 芯片和 Windows on Arm 设备选 `arm64`。Windows 双击 `deziro-canvas.exe` 即可启动，`practice.cmd` 可打开独立试写窗口。

**Linux 中文显示**　v0.1.2 为工具栏、设置和试写窗口启用了程序自带的 Noto Sans SC 后备字体，无需安装到系统。如果 v0.1.1 的中文按钮为空白，可先在设置里切换到 English，点「Check for updates」，或从本页下载新版。

### 检查更新

从 v0.1.1 开始，在设置底部的「软件更新」点「检查更新」。有新版本时，点「下载并校验」，校验通过后点「显示文件」。请先把压缩包复制到其他目录，或解压到新目录，再退出旧版。重新检查或退出会清理临时文件。应用不会自行覆盖程序、启动新版或在后台轮询。

v0.1.0 需要从上面的下载链接手动升级一次。应用内检查使用 [Deziro SDK](https://github.com/qiyuanhuakai/dezirosdk/releases/tag/v0.2.0-dev.2) 校验官网的签名目录。签名或时效检查失败时，下载会暂停。离线时仍可正常书写。

### 独立验证下载

每个版本都附有 `SHA256SUMS.txt`。将它放到压缩包旁，可用 PowerShell 的 `Get-FileHash` 核对，或在有 GNU coreutils 的系统上运行 `sha256sum -c SHA256SUMS.txt --ignore-missing`。

从 v0.1.1 开始，六个归档和校验表由同一次 GitHub Actions 构建证明覆盖。将发布页里的 `provenance.sigstore.json` 和要检查的归档放在一起，用 [GitHub CLI](https://cli.github.com/manual/gh_attestation_verify) 验证。以下命令适用于 Bash 和 PowerShell，读取 v0.1.2 标签指向的提交。其他平台只需替换归档文件名。

~~~sh
gh attestation verify deziro-canvas_0.1.2_windows_amd64.zip --repo qiyuanhuakai/dezirocanvas --bundle provenance.sigstore.json --source-ref refs/tags/v0.1.2 --source-digest "$(gh api repos/qiyuanhuakai/dezirocanvas/git/ref/tags/v0.1.2 --jq .object.sha)" --signer-workflow qiyuanhuakai/dezirocanvas/.github/workflows/release.yml --deny-self-hosted-runners
~~~

GitHub 构建证明和应用内的更新目录签名各有用途。这次发布没有附加 Windows Authenticode 签名或 macOS 公证。

### 复现和验收

复现 [v0.1.1](https://github.com/qiyuanhuakai/dezirocanvas/tree/v0.1.1) 时，请在检出前选择与[构建任务](https://github.com/qiyuanhuakai/dezirocanvas/actions/runs/52147804370)一致的换行方式。Windows 使用 `core.autocrlf=true`，Linux 和 macOS 使用 `false`。使用 Go 1.27.5 与该标签下的 [release.yml](https://github.com/qiyuanhuakai/dezirocanvas/blob/v0.1.1/.github/workflows/release.yml) 参数，在干净目录构建，将输出放在源码树外。比较解压后的程序，压缩包时间戳可能不同。

从 v0.1.2 起，[.gitattributes](.gitattributes) 统一 Go 源码、模块文件和两份嵌入程序的字体许可文本的换行。在干净检出中按 [v0.1.2 工作流](https://github.com/qiyuanhuakai/dezirocanvas/blob/v0.1.2/.github/workflows/release.yml) 构建即可。维护者更新 `app.go` 中的版本号后，请运行 `go generate ./assets` 并提交更新的两份 Windows 资源。打包时会核对程序属性与版本号。

官网完成部署后，维护者可在 [CI](https://github.com/qiyuanhuakai/dezirocanvas/actions/workflows/ci.yml) 手动选择 `public_updates`。请在源码版本与已批准版本一致时运行。六种系统和架构各自通过设置页检查当前版本，再用同一控制器模拟旧版本、下载并校验归档。测试确认文件路径传给定位回调，并在退出时清理临时文件。它不会打开文件管理器、运行下载的程序或替换已安装应用。常规推送和拉取请求仍使用离线测试。

## 开源协议（License）与致谢

- **手动更新**使用 [Deziro SDK v0.2.0-dev.2](https://github.com/qiyuanhuakai/dezirosdk/tree/sdk/v0.2.0-dev.2/sdk)，遵循 [MITNC-1.0](https://github.com/qiyuanhuakai/dezirosdk/blob/v0.2.0-dev.2/LICENSE)。

- **DeziroCanvas 源代码**：采用 **[MITNC-1.0](LICENSE)**（MIT + NO CLAUDE，`SPDX-License-Identifier: LicenseRef-MITNC-1.0`）协议开源，完整许可文本见根目录 [LICENSE](LICENSE)。第 2 条列出了对 Anthropic 及相关方的限制。
- **UI 控件与主题**：采用 [deziro-ui v0.10.2](https://github.com/qiyuanhuakai/deziro-ui/tree/v0.10.2/packages/ui-native)（`packages/ui-native`，双许可 `MITNC-1.0 OR GPL-3.0-only`，本项目依 `MITNC-1.0` 使用，无 `ui-presets` 依赖）原生控件及随附的 **平白（FlatWhite）**、**液态玻璃（Liquid Glass）** 主题；其他第三方 Go 依赖保留各自开源许可。
- **可选笔顺参考**取自 [Hanzi Writer Data](https://github.com/chanind/hanzi-writer-data)，源自 [Make Me a Hanzi](https://github.com/skishore/makemeahanzi)。[参考数据](hanzi/README.md)按独立的 [ARPHIC PUBLIC LICENSE](hanzi/ARPHICPL.TXT) 分发，项目根目录的许可不适用于这些数据。
- **内置字体**：
  - 拟真手写体速打功能内嵌开源手写字体 **龙藏体（Long Cang）**（[googlefonts/longcang](https://github.com/googlefonts/longcang)），基于 **SIL Open Font License 1.1** 协议发布，完整许可文本见 [internal/handwrite/fonts/OFL.txt](internal/handwrite/fonts/OFL.txt)。
  - 清晰打印体速打功能内嵌开源无衬线静态字体 **Noto Sans SC（思源黑体简体中文）**（[notofonts/noto-cjk](https://github.com/notofonts/noto-cjk)），基于 **SIL Open Font License 1.1** 协议发布，完整许可文本见 [internal/handwrite/fonts/OFL-NotoSansSC.txt](internal/handwrite/fonts/OFL-NotoSansSC.txt)。
