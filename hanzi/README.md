# 可选汉字笔顺参考数据

本目录的 `medians.txt` 独立于 DeziroCanvas 程序，依据随附的 [ARPHIC PUBLIC LICENSE](ARPHICPL.TXT) 分发。Copyright © 1999 Arphic Technology Co., Ltd. 无担保。可以依照该许可复制、修改和再分发这些数据。项目根目录的 MITNC 许可及其限制不适用于这些数据。

数据取自 [Hanzi Writer Data 2.0.1](https://www.npmjs.com/package/hanzi-writer-data/v/2.0.1)，由 David Chanin 整理，源自 [Make Me a Hanzi](https://github.com/skishore/makemeahanzi)。2026 年 12 月 26 日，DeziroCanvas 将非空笔画中线转换成 UTF-8 纯文本，坐标取整、纵坐标改为 900 减去原值，省略字形轮廓。每行一个字，竖线分隔笔画。原始许可文件未改动。

程序仅在本地读取这些中线，辅助估计连续鼠标轨迹中可能的移笔位置。它不会用这些线条替换你的书写。移走本目录后仍可运行，重新启动即可仅使用内置分笔逻辑。

## Reproducing the data

The independent stroke data in `medians.txt` is freely available under the unmodified [ARPHIC PUBLIC LICENSE](ARPHICPL.TXT), without warranty. The application's MITNC terms do not apply to this data. Attribution and the conversion date are recorded at the top of the file.

With the source checkout, download the [original 2.0.1 npm archive](https://registry.npmjs.org/hanzi-writer-data/-/hanzi-writer-data-2.0.1.tgz) and run `python tools/prepare_hanzi.py hanzi-writer-data-2.0.1.tgz hanzi`. The converter checks the archive digest before reading it.
