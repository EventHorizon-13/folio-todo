// SPDX-License-Identifier: MPL-2.0
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unsafe"

	"folio/internal/engine"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

type colors struct{ surface, rail, card, hover, selected, text, secondary, blue, border walk.Color }

func rgb(v uint32) walk.Color { return walk.RGB(byte(v>>16), byte(v>>8), byte(v)) }

var light = colors{rgb(0xF3F5F7), rgb(0xFDFDFE), rgb(0xFFFFFF), rgb(0xEAF0F8), rgb(0xE0EAF8), rgb(0x24272B), rgb(0x616B76), rgb(0x2866B2), rgb(0xE4E8ED)}
var dark = colors{rgb(0x1D1D20), rgb(0x252529), rgb(0x2A2A2F), rgb(0x34343A), rgb(0x3A3C45), rgb(0xF3F3F5), rgb(0xADB6C1), rgb(0x91A9BD), rgb(0x494A50)}
var paintPalette colors
var darkMode bool
var inputHint, findHint, settingHint bool
var themeMode = "system"
var navPanel, taskPanel, addPanel, searchPanel *walk.Composite
var header, navHeader, plusButton, targetButton, createListButton, emptyState *walk.CustomWidget
var fontMain, fontSmall, fontTitle, fontNavTitle, fontDone, fontSymbol *walk.Font
var viewTitle, viewSubtitle string
var listNames = map[string]string{}

type navRow struct{ id, title, icon string }

var smartRows = []navRow{{engine.ViewToday, "我的一天", "sun"}, {engine.ViewImportant, "重要", "star"}, {engine.ViewPlanned, "计划", "calendar"}, {engine.ViewAll, "所有任务", "all"}}
var navRows []navRow
var narrowOpen, wideHidden, responsiveBusy bool
var lastWide bool
var daySeen string
var dwm = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
var dwmFlush = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmFlush")
var dwmGet = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
var legacyFrameBusy, legacyFramePending bool

func displayTitle(id string) string {
	for _, r := range smartRows {
		if r.id == id {
			return r.title
		}
	}
	if t := listNames[id]; t != "" {
		return t
	}
	if id == engine.Inbox {
		return "收件箱"
	}
	return "任务"
}
func destination() string {
	if engine.IsSmart(current) {
		if targetList != engine.Inbox && listNames[targetList] == "" {
			targetList = engine.Inbox
		}
		return targetList
	}
	return current
}
func newTaskDay() string {
	if current == engine.ViewToday {
		return engine.DateKey(time.Now())
	}
	return ""
}
func newTaskPriority() string {
	if current == engine.ViewImportant {
		return "high"
	}
	return ""
}
func newTaskDue() string {
	if current == engine.ViewPlanned {
		return engine.DateKey(time.Now())
	}
	return ""
}
func dayLabel(t time.Time) string {
	return fmt.Sprintf("%d月%d日，星期%s", int(t.Month()), t.Day(), []string{"日", "一", "二", "三", "四", "五", "六"}[int(t.Weekday())])
}
func readThemeMode() {
	var v struct{ Theme string }
	if b, e := os.ReadFile(filepath.Join(store.Dir, "appearance.json")); e == nil && json.Unmarshal(b, &v) == nil {
		if v.Theme == "light" || v.Theme == "dark" || v.Theme == "system" {
			themeMode = v.Theme
		}
	}
}
func wantDark() bool {
	if themeMode == "light" {
		return false
	}
	if themeMode == "dark" {
		return true
	}
	var k windows.Handle
	if e := windows.RegOpenKeyEx(windows.HKEY_CURRENT_USER, windows.StringToUTF16Ptr(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`), 0, windows.KEY_QUERY_VALUE, &k); e != nil {
		return false
	}
	defer windows.RegCloseKey(k)
	var v, typ uint32
	n := uint32(4)
	e := windows.RegQueryValueEx(k, windows.StringToUTF16Ptr("AppsUseLightTheme"), nil, &typ, (*byte)(unsafe.Pointer(&v)), &n)
	return e == nil && typ == windows.REG_DWORD && n == 4 && v == 0
}
func updatePalette(d bool) {
	darkMode = d
	paintPalette = light
	if d {
		paintPalette = dark
	}
	bg = paintPalette.surface
	ink = paintPalette.text
	muted = paintPalette.secondary
	accent = paintPalette.blue
}
func setThemeMode(m string) {
	if m != "system" && m != "light" && m != "dark" {
		return
	}
	b, _ := json.Marshal(struct{ Theme string }{m})
	p := filepath.Join(store.Dir, "appearance.json")
	if e := os.WriteFile(p+".new", b, 0600); e != nil {
		errBox(e)
		return
	}
	if e := replaceFile(p+".new", p); e != nil {
		errBox(e)
		return
	}
	themeMode = m
	applyWorkspaceTheme(wantDark())
}
func checkSystemTheme() {
	if d := wantDark(); d != darkMode {
		applyWorkspaceTheme(d)
	}
}
func background(w walk.Window, k walk.Color) {
	b, e := walk.NewSolidColorBrush(k)
	if e == nil {
		w.SetBackground(b)
	}
}
func styleNative(w walk.Window, flat bool) {
	if w == nil {
		return
	}
	if flat {
		h := w.Handle()
		style := win.GetWindowLong(h, win.GWL_STYLE)
		win.SetWindowLong(h, win.GWL_STYLE, style&^int32(win.WS_BORDER|win.WS_HSCROLL))
		ex := win.GetWindowLong(h, win.GWL_EXSTYLE)
		win.SetWindowLong(h, win.GWL_EXSTYLE, ex&^win.WS_EX_CLIENTEDGE)
		win.SetWindowPos(h, 0, 0, 0, 0, 0, win.SWP_NOSIZE|win.SWP_NOMOVE|win.SWP_NOZORDER|win.SWP_NOACTIVATE|win.SWP_FRAMECHANGED)
	}
	theme := "Explorer"
	if darkMode {
		theme = "DarkMode_Explorer"
	}
	win.SetWindowTheme(w.Handle(), windows.StringToUTF16Ptr(theme), nil)
}

// An old maximized DWM frame does not resize when SetWindowPos is requested.
// Refresh the cached frame with a no-animation, no-paint restore/re-maximize.
// Retain the exact original WINDOWPLACEMENT (including its normal restore
// bounds), and use a temporary near-fullscreen rect to avoid a visible jump.
// Never activate an unrelated foreground window; an inactive maximized app
// will complete its pending frame refresh on next activation.
func refreshLegacyMaximized(h win.HWND, rc win.RECT) {
	if legacyFrameBusy || win.GetForegroundWindow() != h {
		legacyFramePending = true
		return
	}
	old := win.WINDOWPLACEMENT{Length: uint32(unsafe.Sizeof(win.WINDOWPLACEMENT{}))}
	if !win.GetWindowPlacement(h, &old) {
		return
	}
	legacyFrameBusy, legacyFramePending = true, false
	defer func() { legacyFrameBusy = false }()
	tmp := old
	tmp.RcNormalPosition = rc
	mi := win.MONITORINFO{CbSize: uint32(unsafe.Sizeof(win.MONITORINFO{}))}
	if m := win.MonitorFromWindow(h, win.MONITOR_DEFAULTTONEAREST); m != 0 && win.GetMonitorInfo(m, &mi) {
		dx, dy := mi.RcWork.Left-mi.RcMonitor.Left, mi.RcWork.Top-mi.RcMonitor.Top
		tmp.RcNormalPosition.Left -= dx
		tmp.RcNormalPosition.Right -= dx
		tmp.RcNormalPosition.Top -= dy
		tmp.RcNormalPosition.Bottom -= dy
	}
	tmp.RcNormalPosition.Right--
	// Suppress DWM's maximize/restore animation while recalculating the
	// non-client frame; restore exactly the prior per-window setting afterward.
	var prior, disable uint32
	disable = 1
	if dwm.Find() == nil {
		if dwmGet.Find() == nil {
			dwmGet.Call(uintptr(h), 3, uintptr(unsafe.Pointer(&prior)), 4)
		}
		if set, _, _ := dwm.Call(uintptr(h), 3, uintptr(unsafe.Pointer(&disable)), 4); set == 0 {
			defer func() { dwm.Call(uintptr(h), 3, uintptr(unsafe.Pointer(&prior)), 4) }()
		}
	}
	win.SendMessage(h, win.WM_SETREDRAW, 0, 0)
	if win.SetWindowPlacement(h, &tmp) {
		win.ShowWindow(h, win.SW_RESTORE)
		win.ShowWindow(h, win.SW_MAXIMIZE)
		win.SetWindowPlacement(h, &old)
	}
	win.SendMessage(h, win.WM_SETREDRAW, 1, 0)
	legacyFramePending = false
}

// The native Win32 non-client area owns titlebar buttons, system menu, move,
// resize and Snap. Windows 11 supports explicit caption colors. On older DWM
// builds the immersive-color flag changes the attributes but can leave the old
// frame bitmap cached until the window geometry is recalculated. Recompute that
// frame with two no-paint SetWindowPos calls and restore the exact outer bounds;
// no style bits, control identities, activation or layout change for the user.
func styleTitle(w walk.Window) {
	if legacyFrameBusy {
		return
	}
	h := w.Handle()
	v := uint32(0)
	if darkMode {
		v = 1
	}
	legacy := true
	if dwm.Find() == nil {
		r, _, _ := dwm.Call(uintptr(h), 20, uintptr(unsafe.Pointer(&v)), 4)
		if r != 0 {
			dwm.Call(uintptr(h), 19, uintptr(unsafe.Pointer(&v)), 4)
		}
		caption := uint32(bg)
		textColor := uint32(ink)
		cr, _, _ := dwm.Call(uintptr(h), 35, uintptr(unsafe.Pointer(&caption)), 4)
		tr, _, _ := dwm.Call(uintptr(h), 36, uintptr(unsafe.Pointer(&textColor)), 4)
		legacy = cr != 0 || tr != 0 || windows.RtlGetVersion().BuildNumber < 22000
	}
	if legacy && win.IsWindowVisible(h) && !win.IsIconic(h) {
		var rc win.RECT
		if win.GetWindowRect(h, &rc) && rc.Right-rc.Left > 4 && rc.Bottom-rc.Top > 4 {
			width, height := rc.Right-rc.Left, rc.Bottom-rc.Top
			wasBusy := responsiveBusy
			responsiveBusy = true
			if win.IsZoomed(h) {
				refreshLegacyMaximized(h, rc)
			} else {
				flags := uint32(win.SWP_NOMOVE | win.SWP_NOZORDER | win.SWP_NOOWNERZORDER | win.SWP_NOACTIVATE | win.SWP_NOREDRAW | win.SWP_NOSENDCHANGING)
				// Shrinking first avoids spilling an edge onto an adjacent monitor.
				win.SetWindowPos(h, 0, 0, 0, width-1, height, flags)
				win.SetWindowPos(h, 0, 0, 0, width, height, flags|win.SWP_FRAMECHANGED)
				if mainW != nil && h == mainW.Handle() {
					legacyFramePending = false
				}
			}
			responsiveBusy = wasBusy
		}
	}
	win.SetWindowPos(h, 0, 0, 0, 0, 0, win.SWP_NOSIZE|win.SWP_NOMOVE|win.SWP_NOZORDER|win.SWP_NOACTIVATE|win.SWP_FRAMECHANGED)
	win.RedrawWindow(h, nil, 0, win.RDW_INVALIDATE|win.RDW_FRAME|win.RDW_ALLCHILDREN|win.RDW_UPDATENOW)
	if dwmFlush.Find() == nil {
		dwmFlush.Call()
	}
}

func applyWorkspaceTheme(d bool) {
	updatePalette(d)
	if mainW == nil {
		return
	}
	for _, w := range []walk.Window{mainW, taskPanel, header, emptyState, items, status} {
		background(w, bg)
	}
	for _, w := range []walk.Window{navPanel, navHeader, sidebar, createListButton} {
		background(w, paintPalette.rail)
	}
	for _, w := range []walk.Window{addPanel, input, plusButton, targetButton, searchPanel, find} {
		background(w, paintPalette.card)
	}
	refreshCueColor()
	status.SetTextColor(muted)
	for _, w := range []walk.Window{items, sidebar, input, find} {
		styleNative(w, true)
		w.Invalidate()
	}
	header.Invalidate()
	navHeader.Invalidate()
	emptyState.Invalidate()
	createListButton.Invalidate()
	plusButton.Invalidate()
	targetButton.Invalidate()
	styleTitle(mainW)
}
func refreshCueColor() {
	if input != nil {
		if inputHint {
			input.SetTextColor(muted)
		} else {
			input.SetTextColor(ink)
		}
	}
	if find != nil {
		if findHint {
			find.SetTextColor(muted)
		} else {
			find.SetTextColor(ink)
		}
	}
}
func cue(w *walk.LineEdit, label string, active *bool) {
	if settingHint {
		return
	}
	settingHint = true
	defer func() { settingHint = false }()
	if w.Focused() {
		if *active {
			*active = false
			w.SetText("")
		}
	} else if strings.TrimSpace(w.Text()) == "" {
		*active = true
		w.SetText(label)
	}
	refreshCueColor()
}
func queryFilter() string {
	if findHint {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(find.Text()))
}
func styleDialog(d *walk.Dialog) {
	styleTitle(d)
	background(d, bg)
	var visit func(w walk.Window)
	visit = func(w walk.Window) {
		switch x := w.(type) {
		case *walk.LineEdit:
			background(x, paintPalette.card)
			x.SetTextColor(ink)
			styleNative(x, false)
		case *walk.TextEdit:
			background(x, paintPalette.card)
			x.SetTextColor(ink)
			styleNative(x, false)
		case *walk.Label:
			x.SetTextColor(muted)
			background(x, bg)
		case *walk.PushButton:
			styleNative(x, false)
		case *walk.ComboBox:
			background(x, paintPalette.card)
			styleNative(x, false)
		default:
			background(w, bg)
		}
		if c, ok := w.(walk.Container); ok {
			for i := 0; i < c.Children().Len(); i++ {
				visit(c.Children().At(i))
			}
		}
	}
	for i := 0; i < d.Children().Len(); i++ {
		visit(d.Children().At(i))
	}
}
func icon(c *walk.Canvas, name string, x, y, size int, color walk.Color, filled bool) {
	brush, e := walk.NewSolidColorBrush(color)
	if e != nil {
		return
	}
	defer brush.Dispose()
	width := 1
	if name == "circle" || name == "check" || name == "sync" || name == "star" {
		width = 2
	}
	p, e := walk.NewGeometricPen(walk.PenSolid, width, brush)
	if e != nil {
		return
	}
	defer p.Dispose()
	l := func(a, b, d, f int) {
		c.DrawLine(p, walk.Point{x + a*size/24, y + b*size/24}, walk.Point{x + d*size/24, y + f*size/24})
	}
	round := func(a, b, w, h int) {
		c.DrawEllipse(p, walk.Rectangle{x + a*size/24, y + b*size/24, w * size / 24, h * size / 24})
	}
	switch name {
	case "menu":
		for _, a := range []int{6, 12, 18} {
			l(4, a, 20, a)
		}
	case "back":
		l(19, 12, 5, 12)
		l(5, 12, 12, 5)
		l(5, 12, 12, 19)
	case "more":
		for _, a := range []int{5, 12, 19} {
			fill(c, color, walk.Rectangle{x + (a-1)*size/24, y + size/2 - 1, 3, 3}, 2)
		}

	case "plus":
		l(12, 4, 12, 20)
		l(4, 12, 20, 12)
	case "check":
		l(6, 12, 10, 16)
		l(10, 16, 18, 7)
	case "circle":
		round(2, 2, 20, 20)
	case "sun":
		round(7, 7, 10, 10)
		for i := 0; i < 8; i++ {
			a := float64(i) * math.Pi / 4
			l(12+int(math.Round(math.Cos(a)*8)), 12+int(math.Round(math.Sin(a)*8)), 12+int(math.Round(math.Cos(a)*11)), 12+int(math.Round(math.Sin(a)*11)))
		}
	case "star":
		if filled {
			txt(c, "★", fontSymbol, color, walk.Rectangle{x, y, size, size}, walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
			break
		}
		pts := make([]walk.Point, 11)
		for i := 0; i <= 10; i++ {
			a := float64(i)*math.Pi/5 - math.Pi/2
			r := float64(size) * .44
			if i%2 == 1 {
				r *= .45
			}
			pts[i] = walk.Point{x + size/2 + int(math.Round(math.Cos(a)*r)), y + size/2 + int(math.Round(math.Sin(a)*r))}
			if i > 0 {
				c.DrawLine(p, pts[i-1], pts[i])
			}
		}
	case "calendar":
		c.DrawRoundedRectangle(p, walk.Rectangle{x + 3*size/24, y + 5*size/24, 18 * size / 24, 16 * size / 24}, walk.Size{3, 3})
		l(3, 10, 21, 10)
		l(7, 3, 7, 8)
		l(17, 3, 17, 8)
	case "inbox":
		l(3, 5, 21, 5)
		l(3, 5, 3, 20)
		l(21, 5, 21, 20)
		l(3, 20, 21, 20)
		l(3, 13, 8, 13)
		l(8, 13, 10, 16)
		l(10, 16, 14, 16)
		l(14, 16, 16, 13)
		l(16, 13, 21, 13)
	case "all", "list":
		for _, v := range []int{6, 12, 18} {
			l(4, v, 6, v)
			l(10, v, 20, v)
		}
	case "sync":
		// Two 130-degree circular arcs, with right-angle arrowheads at tangent endpoints.
		arc := func(start, end float64) {
			var prev walk.Point
			for i := 0; i <= 12; i++ {
				a := (start + (end-start)*float64(i)/12) * math.Pi / 180
				cur := walk.Point{x + size/2 + int(math.Round(float64(size)*.32*math.Cos(a))), y + size/2 + int(math.Round(float64(size)*.32*math.Sin(a)))}
				if i > 0 {
					c.DrawLine(p, prev, cur)
				}
				prev = cur
			}
		}
		arc(205, 335)
		arc(25, 155)
		l(20, 4, 20, 10)
		l(14, 10, 20, 10)
		l(4, 20, 4, 14)
		l(10, 14, 4, 14)

	case "chevron":
		l(6, 9, 12, 15)
		l(12, 15, 18, 9)
	}
}
func fill(c *walk.Canvas, k walk.Color, b walk.Rectangle, r int) {
	if b.Width <= 0 || b.Height <= 0 {
		return
	}
	brush, e := walk.NewSolidColorBrush(k)
	if e != nil {
		return
	}
	defer brush.Dispose()
	if r > 0 {
		c.FillRoundedRectangle(brush, b, walk.Size{r, r})
	} else {
		c.FillRectangle(brush, b)
	}
}
func outline(c *walk.Canvas, k walk.Color, b walk.Rectangle, r int) {
	p, e := walk.NewCosmeticPen(walk.PenSolid, k)
	if e != nil {
		return
	}
	defer p.Dispose()
	c.DrawRoundedRectangle(p, b, walk.Size{r, r})
}
func txt(c *walk.Canvas, s string, f *walk.Font, k walk.Color, b walk.Rectangle, flags walk.DrawTextFormat) {
	if f == nil || b.Width <= 0 || b.Height <= 0 {
		return
	}
	c.DrawText(s, f, k, b, flags|walk.TextNoPrefix)
}

const one = walk.TextSingleLine | walk.TextVCenter | walk.TextEndEllipsis

func workspaceHeader(c *walk.Canvas, b walk.Rectangle) error {
	if header == nil {
		return nil
	}
	w := header.ClientBounds().Width
	h := header.ClientBounds().Height
	fill(c, bg, walk.Rectangle{0, 0, w, h}, 0)
	icon(c, "menu", 7, 8, 20, muted, false)
	txt(c, viewTitle, fontTitle, accent, walk.Rectangle{0, 36, w - 100, 37}, one)
	txt(c, viewSubtitle, fontMain, muted, walk.Rectangle{1, 77, w - 4, 24}, one)
	fill(c, paintPalette.card, walk.Rectangle{w - 78, 38, 34, 34}, 8)
	icon(c, "sync", w-70, 46, 18, muted, false)
	fill(c, paintPalette.card, walk.Rectangle{w - 38, 38, 34, 34}, 8)
	icon(c, "more", w-31, 45, 20, ink, false)
	return nil
}
func headerClick(x, y int, b walk.MouseButton) {
	if b != walk.LeftButton {
		return
	}
	x = walk.IntTo96DPI(x, header.DPI())
	y = walk.IntTo96DPI(y, header.DPI())
	w := header.ClientBounds().Width
	switch {
	case y < 35 && x < 55:
		toggleNav()
	case y >= 33 && y <= 78 && x >= w-43:
		showMore()
	case y >= 33 && y <= 78 && x >= w-85:
		syncNow()
	}
}
func sidebarHeader(c *walk.Canvas, b walk.Rectangle) error {
	if navHeader == nil {
		return nil
	}
	w := navHeader.ClientBounds().Width
	h := navHeader.ClientBounds().Height
	fill(c, paintPalette.rail, walk.Rectangle{0, 0, w, h}, 0)
	icon(c, "back", 4, 6, 20, muted, false)
	txt(c, "拾页待办", fontNavTitle, ink, walk.Rectangle{36, 1, w - 37, 31}, one)
	txt(c, "我的工作区", fontSmall, muted, walk.Rectangle{36, 32, w - 37, 20}, one)
	return nil
}
func drawCreate(c *walk.Canvas, b walk.Rectangle) error {
	if createListButton != nil {
		q := createListButton.ClientBounds()
		fill(c, paintPalette.rail, q, 0)
		icon(c, "plus", 8, 10, 18, accent, false)
		txt(c, "新建列表", fontMain, accent, walk.Rectangle{36, 0, q.Width - 36, q.Height}, one)
	}
	return nil
}
func drawPlus(c *walk.Canvas, b walk.Rectangle) error {
	if plusButton != nil {
		q := plusButton.ClientBounds()
		fill(c, paintPalette.card, q, 0)
		icon(c, "plus", 8, (q.Height-20)/2, 20, accent, false)
	}
	return nil
}
func drawTarget(c *walk.Canvas, b walk.Rectangle) error {
	if targetButton != nil {
		q := targetButton.ClientBounds()
		fill(c, paintPalette.card, q, 0)
		fill(c, paintPalette.surface, walk.Rectangle{0, 6, q.Width - 2, q.Height - 12}, 7)
		txt(c, displayTitle(destination()), fontSmall, muted, walk.Rectangle{8, 0, q.Width - 27, q.Height}, one)
		icon(c, "chevron", q.Width-22, (q.Height-15)/2, 15, muted, false)
	}
	return nil
}
func drawEmpty(c *walk.Canvas, b walk.Rectangle) error {
	if emptyState == nil {
		return nil
	}
	q := emptyState.ClientBounds()
	fill(c, bg, q, 0)
	y := q.Height/2 - 54
	if y < 10 {
		y = 10
	}
	fill(c, paintPalette.card, walk.Rectangle{q.Width/2 - 28, y, 56, 56}, 18)
	icon(c, "sun", q.Width/2-18, y+10, 36, accent, false)
	title := "这里还没有任务"
	sub := "在下方添加任务，或打开侧边栏浏览全部任务"
	if current == engine.ViewToday {
		title = "让今天井井有条"
		sub = "添加任务，或从其他列表选入我的一天"
	}
	if current == engine.ViewImportant {
		title = "重要的事，留在这里"
		sub = "点击任务右侧的星标"
	}
	txt(c, title, fontNavTitle, ink, walk.Rectangle{10, y + 65, q.Width - 20, 30}, one|walk.TextCenter)
	txt(c, sub, fontSmall, muted, walk.Rectangle{10, y + 98, q.Width - 20, 44}, walk.TextWordbreak|walk.TextCenter)
	return nil
}

type navigationPainter struct{}

func (*navigationPainter) ItemHeightDependsOnWidth() bool { return false }
func (*navigationPainter) DefaultItemHeight() int {
	d := 96
	if sidebar != nil {
		d = sidebar.DPI()
	}
	return walk.IntFrom96DPI(39, d)
}
func (p *navigationPainter) ItemHeight(i, w int) int { return p.DefaultItemHeight() }
func (*navigationPainter) StyleItem(s *walk.ListItemStyle) {
	i := s.Index()
	if i < 0 || i >= len(navRows) {
		return
	}
	c := s.Canvas()
	if c == nil {
		return
	}
	b := s.Bounds()
	v := navRows[i]
	fill(c, paintPalette.rail, b, 0)
	k := ink
	if current == v.id {
		fill(c, paintPalette.selected, walk.Rectangle{b.X, b.Y + 2, b.Width - 2, b.Height - 4}, 7)
		fill(c, accent, walk.Rectangle{b.X + 1, b.Y + 8, 3, b.Height - 16}, 2)
		k = accent
	}
	icon(c, v.icon, b.X+11, b.Y+10, 18, k, false)
	txt(c, v.title, fontMain, k, walk.Rectangle{b.X + 42, b.Y, b.Width - 48, b.Height}, one)
}

type taskPainter struct{}

func (*taskPainter) ItemHeightDependsOnWidth() bool { return false }
func (*taskPainter) DefaultItemHeight() int {
	d := 96
	if items != nil {
		d = items.DPI()
	}
	return walk.IntFrom96DPI(57, d)
}
func taskLines(v engine.Versioned, width int) int {
	available := width - 100
	if available < 80 {
		available = 80
	}
	n := 1
	used := 0
	for _, r := range v.Title {
		advance := 8
		if r > 127 {
			advance = 14
		}
		if r == '\n' || used+advance > available {
			n++
			used = 0
		}
		if r != '\n' {
			used += advance
		}
		if n >= 10 {
			break
		}
	}
	return n
}
func (p *taskPainter) ItemHeight(i, w int) int { return p.DefaultItemHeight() }
func (*taskPainter) StyleItem(s *walk.ListItemStyle) {
	i := s.Index()
	if i < 0 || i >= len(rows) {
		return
	}
	c := s.Canvas()
	if c == nil {
		return
	}
	v := rows[i]
	b := s.Bounds()
	fill(c, bg, b, 0)
	card := walk.Rectangle{b.X, b.Y + 1, b.Width - 2, b.Height - 4}
	col := paintPalette.card
	if items.CurrentIndex() == i {
		col = paintPalette.hover
	}
	fill(c, col, card, 8)
	if !darkMode {
		outline(c, paintPalette.border, card, 8)
	}
	circ := walk.Rectangle{b.X + 12, b.Y + 13, 20, 20}
	if v.Done {
		brush, e := walk.NewSolidColorBrush(accent)
		if e == nil {
			c.FillEllipse(brush, circ)
			brush.Dispose()
		}
		icon(c, "check", circ.X, circ.Y, 20, bg, false)
	} else {
		icon(c, "circle", circ.X, circ.Y, 20, muted, false)
	}
	f := fontMain
	tc := ink
	if v.Done {
		f = fontDone
		tc = muted
	}
	titleH := 18
	txt(c, v.Title, f, tc, walk.Rectangle{b.X + 43, b.Y + 9, b.Width - 88, titleH}, one)
	meta := displayTitle(v.List)
	if v.Conflict {
		meta += " · 冲突副本"
	}
	if v.Due != "" {
		due := v.Due
		if len(due) > 10 {
			due = due[:10]
		}
		meta += " · " + due
	}
	if len(v.Steps) > 0 {
		n := 0
		for _, a := range v.Steps {
			if a.Done {
				n++
			}
		}
		meta += fmt.Sprintf(" · %d/%d", n, len(v.Steps))
	}
	txt(c, meta, fontSmall, muted, walk.Rectangle{b.X + 43, b.Y + 10 + titleH, b.Width - 88, 21}, one)
	icon(c, "star", b.X+b.Width-36, b.Y+12, 20, accent, engine.Important(v.Record))
}

var rowTip string

func taskHover(x, y int, _ walk.MouseButton) {
	if items == nil {
		return
	}
	n := uint32(win.SendMessage(items.Handle(), win.LB_ITEMFROMPOINT, 0, uintptr(uint32(uint16(x))|uint32(uint16(y))<<16)))
	i := int(win.LOWORD(n))
	tip := ""
	if win.HIWORD(n) == 0 && i >= 0 && i < len(rows) {
		v := rows[i]
		if taskLines(v, items.ClientBounds().Width) > 1 {
			r := []rune(v.Title)
			if len(r) > 400 {
				r = r[:400]
			}
			tip = string(r)
		}
	}
	if tip != rowTip {
		rowTip = tip
		items.SetToolTipText(tip)
	}
}
func taskClick(x, y int, b walk.MouseButton) {
	if items == nil || b != walk.LeftButton {
		return
	}
	packed := uintptr(uint32(uint16(x)) | uint32(uint16(y))<<16)
	result := uint32(win.SendMessage(items.Handle(), win.LB_ITEMFROMPOINT, 0, packed))
	if win.HIWORD(result) != 0 {
		return
	}
	i := int(win.LOWORD(result))
	if i < 0 || i >= len(rows) {
		return
	}
	var rc win.RECT
	if int32(win.SendMessage(items.Handle(), win.LB_GETITEMRECT, uintptr(i), uintptr(unsafe.Pointer(&rc)))) < 0 {
		return
	}
	if y < int(rc.Top) || y >= int(rc.Bottom) {
		return
	}
	dx := walk.IntTo96DPI(x-int(rc.Left), items.DPI())
	w := walk.IntTo96DPI(int(rc.Right-rc.Left), items.DPI())
	v := rows[i]
	if dx < 43 {
		mainW.Synchronize(func() { changed(engine.Toggle(v)) })
	} else if dx >= w-44 {
		mainW.Synchronize(func() { changed(engine.Star(v)) })
	}
}

type popupItem struct {
	text string
	fn   func()
}

func popup(xs []popupItem) {
	h := win.CreatePopupMenu()
	if h == 0 {
		return
	}
	defer win.DestroyMenu(h)
	for i, v := range xs {
		m := win.MENUITEMINFO{CbSize: uint32(unsafe.Sizeof(win.MENUITEMINFO{})), FMask: win.MIIM_ID | win.MIIM_STRING | win.MIIM_FTYPE, WID: uint32(i + 1), DwTypeData: windows.StringToUTF16Ptr(v.text), FType: win.MFT_STRING}
		if v.fn == nil {
			m.FMask = win.MIIM_FTYPE
			m.FType = win.MFT_SEPARATOR
		}
		win.InsertMenuItem(h, uint32(i), true, &m)
	}
	var p win.POINT
	win.GetCursorPos(&p)
	n := win.TrackPopupMenu(h, win.TPM_RETURNCMD|win.TPM_NONOTIFY|win.TPM_RIGHTBUTTON, p.X, p.Y, 0, mainW.Handle(), nil)
	if n > 0 && int(n) <= len(xs) && xs[n-1].fn != nil {
		xs[n-1].fn()
	}
}
func chooseTarget() {
	a := make([]popupItem, 0, len(lists))
	add := func(r engine.Versioned) {
		id := r.ID
		name := r.Title
		if id == destination() {
			name = "✓  " + name
		}
		a = append(a, popupItem{name, func() { targetList = id; targetButton.Invalidate(); input.SetFocus() }})
	}
	for _, r := range lists {
		if r.ID == engine.Inbox && !r.Archived {
			add(r)
		}
	}
	for _, r := range lists {
		if r.ID != engine.Inbox && r.ID != "" && !r.Archived {
			add(r)
		}
	}
	a = append(a, popupItem{"", nil}, popupItem{"新建列表…", func() { editList(false) }})
	popup(a)
}

func showMore() {
	a := []popupItem{{"自动同步设置…", configSync}, {"立即同步   Ctrl+R", syncNow}, {"检查更新   Ctrl+U", checkUpdate}, {"", nil}, {"导入任务…   Ctrl+O", importFile}, {"完整备份…   Ctrl+B", backup}, {"", nil}, {"外观：" + modeLabel("system"), func() { setThemeMode("system") }}, {"外观：" + modeLabel("light"), func() { setThemeMode("light") }}, {"外观：" + modeLabel("dark"), func() { setThemeMode("dark") }}, {"", nil}, {"新建列表   Ctrl+L", func() { editList(false) }}}
	if !engine.IsSmart(current) {
		a = append(a, popupItem{"重命名列表…", func() { editList(true) }})
	}
	a = append(a, popupItem{"切换归档视图", func() { showArchive = !showArchive; refreshTasks() }})
	if _, ok := selected(); ok {
		a = append(a, popupItem{"编辑任务… Ctrl+E", editTask}, popupItem{"完成 / 恢复 Ctrl+D", toggle}, popupItem{"标记重要 / 取消 Ctrl+I", starTask}, popupItem{"加入 / 移出我的一天 Ctrl+M", dayTask}, popupItem{"归档 / 取回", archive}, popupItem{"合并冲突", resolve})
	}
	a = append(a, popupItem{"", nil}, popupItem{"关于与快捷键…", helpWorkspace})
	popup(a)
}
func modeLabel(m string) string {
	s := map[string]string{"system": "跟随系统", "light": "浅色", "dark": "深色"}[m]
	if themeMode == m {
		return s + " ✓"
	}
	return s
}
func helpWorkspace() {
	notify("拾页待办 · Folio", "0.2.0 · Windows 原生\nCtrl+K 查找列表，回车切换；Ctrl+N 新建任务，回车保存。\n圆圈完成，星标重要；双击任务查看详情，Ctrl+M 加到我的一天。\nCtrl+R 同步、Ctrl+U 检查更新；同步可离线运行。")
}
func toggleNav() {
	if mainW.ClientBounds().Width >= 760 {
		wideHidden = !wideHidden
	} else {
		narrowOpen = !narrowOpen
	}
	responsive()
}
func closeNarrowNav() {
	if mainW != nil && mainW.ClientBounds().Width < 760 {
		narrowOpen = false
		responsive()
	}
}

// The frame is anchored in 96-DPI logical units; native controls retain
// IME, keyboard, scrolling and accessibility. Unlike a greedy VBox, the
// list consumes exactly the remaining client space on every resize.
func responsive() {
	if mainW == nil || navPanel == nil || taskPanel == nil || responsiveBusy {
		return
	}
	responsiveBusy = true
	defer func() { responsiveBusy = false }()
	q := mainW.ClientBounds()
	w, h := q.Width, q.Height
	if w < 1 || h < 1 {
		return
	}
	wide := w >= 760
	if wide != lastWide {
		narrowOpen = false
		lastWide = wide
	}
	nw := 0
	if wide && !wideHidden {
		nw = 234
	}
	if !wide && narrowOpen {
		nw = w
	}
	navPanel.SetVisible(nw > 0)
	taskPanel.SetVisible(nw < w)
	if nw > 0 {
		navPanel.SetBounds(walk.Rectangle{0, 0, nw, h})
		navHeader.SetBounds(walk.Rectangle{14, 12, nw - 28, 56})
		searchPanel.SetBounds(walk.Rectangle{14, 75, nw - 28, 36})
		find.SetBounds(walk.Rectangle{10, 7, nw - 48, 23})
		sidebar.SetBounds(walk.Rectangle{10, 121, nw - 20, maxi(50, h-174)})
		createListButton.SetBounds(walk.Rectangle{14, h - 47, nw - 28, 37})
	}
	if nw < w {
		tw := w - nw
		taskPanel.SetBounds(walk.Rectangle{nw, 0, tw, h})
		m := 20
		ww := maxi(80, tw-2*m)
		header.SetBounds(walk.Rectangle{m, 10, ww, 106})
		listH := maxi(40, h-116-73)
		items.SetBounds(walk.Rectangle{m, 116, ww, listH})
		emptyState.SetBounds(walk.Rectangle{m, 116, ww, listH})
		addPanel.SetBounds(walk.Rectangle{m, h - 68, ww, 44})
		plusButton.SetBounds(walk.Rectangle{4, 4, 35, 36})
		destWidth := 0
		if engine.IsSmart(current) {
			destWidth = 112
		}
		input.SetBounds(walk.Rectangle{44, 10, maxi(20, ww-52-destWidth), 24})
		targetButton.SetBounds(walk.Rectangle{ww - destWidth - 6, 4, destWidth, 36})
		status.SetBounds(walk.Rectangle{m, h - 21, ww, 17})
	}
}
func maxi(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func chooseNav(i int) {
	if i < 0 || i >= len(navRows) {
		return
	}
	current = navRows[i].id
	if !engine.IsSmart(current) {
		targetList = current
	}
	showArchive = false
	refreshTasks()
	closeNarrowNav()
}
func searchNav() {
	if mainW.ClientBounds().Width >= 760 {
		wideHidden = false
	} else {
		narrowOpen = true
	}
	responsive()
	find.SetFocus()
	find.SetTextSelection(0, -1)
}
func shortcut(key walk.Key, fn func()) {
	a := walk.NewAction()
	a.SetShortcut(walk.Shortcut{Modifiers: walk.ModControl, Key: key})
	a.Triggered().Attach(fn)
	mainW.ShortcutActions().Add(a)
}
func createWorkspace() error {
	readThemeMode()
	updatePalette(wantDark())
	fontMain, _ = walk.NewFont("Microsoft YaHei UI", 10, 0)
	fontSmall, _ = walk.NewFont("Microsoft YaHei UI", 9, 0)
	fontTitle, _ = walk.NewFont("Microsoft YaHei UI", 23, walk.FontBold)
	fontNavTitle, _ = walk.NewFont("Microsoft YaHei UI", 14, walk.FontBold)
	fontDone, _ = walk.NewFont("Microsoft YaHei UI", 10, walk.FontStrikeOut)
	fontSymbol, _ = walk.NewFont("Segoe UI Symbol", 14, 0)
	for _, f := range []*walk.Font{fontMain, fontSmall, fontTitle, fontNavTitle, fontDone, fontSymbol} {
		if f == nil {
			return fmt.Errorf("无法初始化原生字体")
		}
	}
	fixed := func(h int) Size { return Size{Height: h} }
	e := (MainWindow{AssignTo: &mainW, Title: "拾页待办 · Folio", Visible: false, MinSize: Size{Width: 400, Height: 485}, Size: Size{Width: 500, Height: 700}, Font: Font{Family: "Microsoft YaHei UI", PointSize: 10}, Background: SolidColorBrush{Color: bg}, Layout: HBox{MarginsZero: true, SpacingZero: true}, Children: []Widget{
		Composite{AssignTo: &navPanel, StretchFactor: 1, MinSize: Size{Width: 218}, MaxSize: Size{Width: 238}, Background: SolidColorBrush{Color: paintPalette.rail}, Children: []Widget{
			CustomWidget{AssignTo: &navHeader, MinSize: fixed(56), MaxSize: fixed(56), PaintMode: PaintNoErase, InvalidatesOnResize: true, Paint: sidebarHeader, ToolTipText: "返回任务", OnMouseUp: func(x, y int, b walk.MouseButton) {
				if b == walk.LeftButton {
					toggleNav()
				}
			}},
			Composite{AssignTo: &searchPanel, MinSize: fixed(36), MaxSize: fixed(36), Background: SolidColorBrush{Color: paintPalette.card}, Children: []Widget{LineEdit{AssignTo: &find, StretchFactor: 1, OnTextChanged: func() {
				if !locked && !settingHint {
					refreshLists(false)
				}
			}, OnKeyDown: func(k walk.Key) {
				if k == walk.KeyReturn && len(navRows) > 0 {
					chooseNav(0)
					input.SetFocus()
				}
			}}}},
			ListBox{AssignTo: &sidebar, Model: []string{}, ItemStyler: &navigationPainter{}, StretchFactor: 1, OnCurrentIndexChanged: func() {
				if !locked && sidebar != nil {
					chooseNav(sidebar.CurrentIndex())
				}
			}},
			CustomWidget{AssignTo: &createListButton, MinSize: fixed(38), MaxSize: fixed(38), PaintMode: PaintNoErase, InvalidatesOnResize: true, Paint: drawCreate, OnMouseUp: func(x, y int, b walk.MouseButton) {
				if b == walk.LeftButton {
					editList(false)
				}
			}, ToolTipText: "新建列表 · Ctrl+L"},
		}},
		Composite{AssignTo: &taskPanel, StretchFactor: 4, Background: SolidColorBrush{Color: bg}, Children: []Widget{
			CustomWidget{AssignTo: &header, MinSize: fixed(106), MaxSize: fixed(106), PaintMode: PaintNoErase, InvalidatesOnResize: true, Paint: workspaceHeader, OnMouseUp: headerClick, ToolTipText: "左侧栏 · 手动同步 · 更多"},
			ListBox{AssignTo: &items, Model: []string{}, ItemStyler: &taskPainter{}, StretchFactor: 1, OnCurrentIndexChanged: preview, OnItemActivated: editTask, OnMouseUp: taskClick, OnMouseMove: taskHover},
			CustomWidget{AssignTo: &emptyState, StretchFactor: 1, PaintMode: PaintNoErase, InvalidatesOnResize: true, Paint: drawEmpty, Visible: false},
			Composite{AssignTo: &addPanel, MinSize: fixed(48), MaxSize: fixed(48), Background: SolidColorBrush{Color: paintPalette.card}, Children: []Widget{
				CustomWidget{AssignTo: &plusButton, MinSize: Size{Width: 36}, MaxSize: Size{Width: 36}, PaintMode: PaintNoErase, InvalidatesOnResize: true, Paint: drawPlus, OnMouseUp: func(x, y int, b walk.MouseButton) {
					if b == walk.LeftButton {
						if inputHint || strings.TrimSpace(input.Text()) == "" {
							input.SetFocus()
						} else {
							addTask()
						}
					}
				}, ToolTipText: "添加任务"},
				LineEdit{AssignTo: &input, StretchFactor: 1, OnKeyDown: func(k walk.Key) {
					if k == walk.KeyReturn {
						addTask()
					}
				}},
				CustomWidget{AssignTo: &targetButton, MinSize: Size{Width: 100}, MaxSize: Size{Width: 122}, PaintMode: PaintNoErase, InvalidatesOnResize: true, Paint: drawTarget, OnMouseUp: func(x, y int, b walk.MouseButton) {
					if b == walk.LeftButton {
						chooseTarget()
					}
				}, ToolTipText: "选择任务所属销售列表"},
			}},
			Label{AssignTo: &status, Text: "本地已就绪", TextColor: muted, Font: Font{Family: "Microsoft YaHei UI", PointSize: 9}, EllipsisMode: EllipsisEnd, MaxSize: fixed(22), MinSize: fixed(22)},
		}},
	}}).Create()
	if e != nil {
		return e
	}
	for _, w := range []walk.Widget{sidebar, items, input, find} {
		w.AsWidgetBase().GraphicsEffects().Clear()
	}
	if mark, e := walk.NewIconFromResourceId(2); e == nil {
		mainW.SetIcon(mark)
	}
	input.FocusedChanged().Attach(func() { cue(input, "添加任务", &inputHint) })
	find.FocusedChanged().Attach(func() { cue(find, "搜索销售或列表", &findHint) })
	cue(input, "添加任务", &inputHint)
	cue(find, "搜索销售或列表", &findHint)
	applyWorkspaceTheme(darkMode)
	mainW.SizeChanged().Attach(responsive)
	responsive()
	for _, x := range []struct {
		k walk.Key
		f func()
	}{{walk.KeyK, searchNav}, {walk.KeyL, func() { editList(false) }}, {walk.KeyN, func() { closeNarrowNav(); input.SetFocus() }}, {walk.KeyO, importFile}, {walk.KeyB, backup}, {walk.KeyE, editTask}, {walk.KeyD, toggle}, {walk.KeyR, syncNow}, {walk.KeyU, checkUpdate}, {walk.KeyI, starTask}, {walk.KeyM, dayTask}} {
		shortcut(x.k, x.f)
	}
	items.KeyDown().Attach(func(k walk.Key) {
		if k == walk.KeySpace {
			toggle()
		}
	})
	return nil
}
func networkFingerprint() string {
	ifs, e := net.Interfaces()
	if e != nil {
		return ""
	}
	var a []string
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addr, _ := i.Addrs()
		for _, s := range addr {
			a = append(a, i.Name+"@"+s.String())
		}
	}
	sort.Strings(a)
	return strings.Join(a, "|")
}
func startWorkspaceWatch() {
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		lastNetwork := networkFingerprint()
		lastScan := time.Now()
		last := time.Now()
		for {
			select {
			case t := <-tick.C:
				changedNetwork := false
				if t.Sub(lastScan) >= 5*time.Second {
					q := networkFingerprint()
					changedNetwork = q != lastNetwork
					lastNetwork = q
					lastScan = t
				}
				resumed := t.Sub(last) > 4*time.Second
				last = t
				mainW.Synchronize(func() {
					checkSystemTheme()
					if legacyFramePending && mainW != nil && win.GetForegroundWindow() == mainW.Handle() {
						styleTitle(mainW)
					}
					if date := engine.DateKey(time.Now()); date != daySeen {
						daySeen = date
						refreshTasks()
					}
					if changedNetwork || resumed {
						schedule.Wake(time.Now())
					}
					tryAutoSync()
				})
			case <-ctx.Done():
				return
			}
		}
	}()
}
