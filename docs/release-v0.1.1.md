## DeziroCanvas v0.1.1

这版加入了手动更新。打开设置，滚动到「软件更新」，点击「检查更新」。发现新版后，可下载并校验对应系统的压缩包，再点「显示文件」。请先复制或解压到新目录，重新检查或退出时会清理临时文件。程序不会自动替换文件、重启或在后台轮询。

**从 v0.1.0 升级**需要先在本页下载一次。Windows 选 `.zip`，Linux 和 macOS 选 `.tar.gz`。Intel 和 AMD 电脑选 `amd64`，Apple 芯片和 Windows on Arm 选 `arm64`。完整解压后启动新目录中的程序。

- 内置更新验证公钥，通过 [Deziro SDK v0.2.0-dev.2](https://github.com/qiyuanhuakai/dezirosdk/releases/tag/v0.2.0-dev.2) 校验官网目录、版本与文件。签名过期、校验失败或离线时，书写功能仍可使用。
- 使用 deziro-ui v0.10.2 和 MyGo Native v1.0.0-beta.17。更新界面支持简体中文、英语和世界语。
- 修复连续构建不同架构时，前一次打包文件污染下一次构建记录的问题。六个归档、`SHA256SUMS.txt` 与 `provenance.sigstore.json` 一起发布。

可按 [下载验证说明](https://github.com/qiyuanhuakai/dezirocanvas/blob/v0.1.1/README.md#独立验证下载) 用 GitHub CLI 核对构建来源。本版没有附加 Windows Authenticode 签名或 macOS 公证。
