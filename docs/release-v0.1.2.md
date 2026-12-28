## DeziroCanvas v0.1.2

修复了部分 Linux 电脑上中文设置项和按钮空白的问题。工具栏、设置和试写窗口会使用程序自带的 Noto Sans SC 后备字体，无需额外安装。Windows 的文件版本和产品版本也已与应用版本同步。

### 从 v0.1.1 更新

1. 打开工具栏的设置，滚动到「软件更新」，点击「检查更新」。如果旧版的中文按钮是空白的，可以先切换到 English。
2. 看到 v0.1.2 后点击「下载并校验」，完成后点击「显示文件」。
3. **先把压缩包复制到其他目录或解压到新目录，再退出旧版。** 重新检查或退出会清理临时下载。退出后启动新目录中的程序，设置页应显示 v0.1.2。

应用不会自动覆盖文件或重启。v0.1.0 及更早版本请直接下载便携包。Windows 选 `.zip`，Linux 和 macOS 选 `.tar.gz`。Intel 和 AMD 电脑选 `amd64`，Apple 芯片和 Windows on Arm 选 `arm64`。

### 下载验证

本版沿用 v0.1.1 的更新公钥与信任根。六个便携包及 `SHA256SUMS.txt` 均有 GitHub Actions 构建来源证明，见[独立验证下载](https://github.com/qiyuanhuakai/dezirocanvas/blob/v0.1.2/README.md#独立验证下载)。未附加 Windows Authenticode 签名或 macOS 公证。
