package world

import (
	"strings"
	"testing"
)

// 测试用：在世界线程里（w.Do 里面）回答预览确认窗 / 挑祭品选单（psconfirm.go）。

// psTestAnswer 回答预览确认窗：BtnYes 会先翻到最后一页再按「确定」；BtnNo 直接取消。不是预览窗就 Fatal。
func psTestAnswer(t testing.TB, w *World, p *entity, button int) {
	t.Helper()
	for range 6 {
		win := p.window
		if win == nil || win.seq != psSeqConfirmDeal {
			t.Fatalf("应先出预览确认窗，实际窗口 %+v", win)
		}
		p.window = nil
		if button == BtnYes && win.buttons&BtnNext != 0 {
			w.psDealReply(p, win, BtnNext, "")
			continue
		}
		w.psDealReply(p, win, button, "")
		return
	}
	t.Fatal("预览页数太多")
}

// psTestPick 在挑祭品选单里选第 k 个候选（从 1 起）。
func psTestPick(t testing.TB, w *World, p *entity, k int) {
	t.Helper()
	win := p.window
	if win == nil || win.seq != psSeqDealPick {
		t.Fatalf("应先出挑祭品选单，实际窗口 %+v", win)
	}
	p.window = nil
	w.psDealReply(p, win, 0, itoa(k))
}

// psTestPreview 现在预览窗的全文（所有页接起来）。
func psTestPreview(p *entity) string {
	if p.psPending == nil || p.psPending.deal == nil {
		return ""
	}
	return strings.Join(p.psPending.pages, "\n")
}
