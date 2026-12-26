## 连续书写，按住一次就能写完多笔

**[下载 Windows x64 版](https://github.com/qiyuanhuakai/dezirocanvas/releases/download/v0.1.0/deziro-canvas_0.1.0_windows_amd64.zip)** · [试写指南](https://github.com/qiyuanhuakai/dezirocanvas/blob/v0.1.0/docs/continuous-writing.md) · [手写模型与离线分笔](https://github.com/qiyuanhuakai/dezirocanvas/blob/v0.1.0/docs/handwriting-models.md)

完整解压后启动 DeziroCanvas。按 `C` 开启连续书写，点击**看示范**。试着按住左键写“三”，画完一横就直接移到下一横的起点，第三横写完才松手。中间不用停，也不用按其他键。

![相同鼠标轨迹的普通画笔、自动分笔和放大盒渲染对比](https://raw.githubusercontent.com/qiyuanhuakai/dezirocanvas/v0.1.0/docs/continuous-demo.png)

### 写错了可以直接改

- **多了线，右键点线。少了笔，右键点缺口。** 橙色预览要断开的部分，绿色预览要接回的部分。如果多余的线正好紧挨误断的笔画，一次点击就能同时修正两处。
- 按住右键从线头拖到线尾，可以自己指定范围。按 `Backspace` 或点**整笔接回**找回上一次连写的完整路线。每次修改都可以撤销。
- **手动分笔**保留全部线，写完后由你选择隐藏哪些段。普通画笔仍是默认模式。

### 其他改进

- 分开记录鼠标输入和预览，改善移动中抬笔时终点缩短、短钩消失的问题。放大盒支持局部撤销、改线和连续书写带。
- 内置小型分笔模型，结合整条路线、笔画交叉和移动速度做判断。压缩包包含 9,574 个汉字的可选笔顺参考，保留 `hanzi` 文件夹即可启用。分笔在本地运行，不上传笔迹。
- Windows 增加可选的鼠标原始输入。双击 `practice.cmd` 可以用自己的鼠标对比普通书写和连续书写。
- 更新应用图标，提供 SVG、PNG、ICO 和 ICNS 四种格式。

**已知限制**　短距离回移、相似的折线和不同笔顺仍可能导致误判。图里“桃”右侧就留有一小段连接。写公式或画连续图形时，可按 `C` 切回普通画笔。

### 选择下载包

| 系统 | Intel / AMD 64 位 | Arm 64 位 |
| --- | --- | --- |
| Windows | [x64 · zip](https://github.com/qiyuanhuakai/dezirocanvas/releases/download/v0.1.0/deziro-canvas_0.1.0_windows_amd64.zip) | [Arm64 · zip](https://github.com/qiyuanhuakai/dezirocanvas/releases/download/v0.1.0/deziro-canvas_0.1.0_windows_arm64.zip) |
| macOS | [Intel · tar.gz](https://github.com/qiyuanhuakai/dezirocanvas/releases/download/v0.1.0/deziro-canvas_0.1.0_darwin_amd64.tar.gz) | [Apple 芯片 · tar.gz](https://github.com/qiyuanhuakai/dezirocanvas/releases/download/v0.1.0/deziro-canvas_0.1.0_darwin_arm64.tar.gz) |
| Linux | [x64 · tar.gz](https://github.com/qiyuanhuakai/dezirocanvas/releases/download/v0.1.0/deziro-canvas_0.1.0_linux_amd64.tar.gz) | [Arm64 · tar.gz](https://github.com/qiyuanhuakai/dezirocanvas/releases/download/v0.1.0/deziro-canvas_0.1.0_linux_arm64.tar.gz) |

可用随附的 [SHA256SUMS.txt](https://github.com/qiyuanhuakai/dezirocanvas/releases/download/v0.1.0/SHA256SUMS.txt) 核对压缩包。笔顺参考的[来源与许可](https://github.com/qiyuanhuakai/dezirocanvas/blob/v0.1.0/hanzi/README.md)随包提供。
