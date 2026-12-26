package practice

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (b *Board) summary() {
	caption("本轮试写对照", 25, navy).Style(style.FontWeight(650))
	caption("两组各写六题，使用相同的鼠标输入和固定笔宽。用时包括重写和改线，不包括评分。", 14, muted)
	row(18).Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
		for _, continuous := range []bool{false, true} {
			s := sum(b.rows, continuous)
			color := navy
			if continuous {
				color = accent
			}
			ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.Padding(22), style.Gap(11),
				style.Background(paper), style.Radius(14), style.BorderColor(frame), style.BorderWidth(1)).Children(func() {
				caption(result{continuous: continuous}.mode(), 17, color).Style(style.FontWeight(650))
				caption(fmt.Sprintf("%.2f 秒", s.elapsed.Seconds()), 29, color).Style(style.FontWeight(650))
				ui.Box().Style(style.Size(style.Fill, 1), style.Background(frame))
				metric := func(name, value string) {
					row(8).Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
						caption(name, 15, muted).Style(style.Grow(1))
						caption(value, 17, navy).Style(style.FontWeight(600))
					})
				}
				metric("按下左键", fmt.Sprintf("%d 次", s.presses))
				metric("整题重写", fmt.Sprintf("%d 次", s.rewrites))
				metric("撤销与改线", fmt.Sprintf("%d 次", s.edits))
				metric("自评可辨", fmt.Sprintf("%d / %d", s.legible, s.count))
				metric("平均跟手感", fmt.Sprintf("%.1f / 5", float64(s.feel)/float64(s.count)))
			})
		}
	})
	status := ui.NewSignal("本轮数据仅在内存中保留，复制的表格不含笔迹。")
	row(12).Style(style.Width(style.Fill)).Children(func() {
		ui.Text(status).Style(style.Grow(1), style.TextColor(muted), style.FontSize(14))
		button("复制表格", false, func() {
			if b.copyTable == nil || b.copyTable(table(b.rows)) != nil {
				status.Set("剪贴板暂不可用，请重试。")
				return
			}
			status.Set("已复制 12 条试写记录，可粘贴到表格中。")
		})
		button("交换顺序再试", true, func() {
			b.rows = nil
			b.reverse = !b.reverse
			b.page.Set(0)
		})
	})
}
