// SPDX-License-Identifier: MPL-2.0
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"folio/internal/engine"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unsafe"
)

var mainW *walk.MainWindow
var sidebar, items *walk.ListBox
var input, find *walk.LineEdit
var heading, sub, status, detail *walk.Label
var lists, rows []engine.Versioned
var current = engine.Inbox
var locked, showArchive, syncing bool
var store *engine.Store
var remote engine.Remote
var bg = walk.RGB(248, 248, 243)
var ink = walk.RGB(29, 49, 48)
var muted = walk.RGB(80, 101, 94)
var accent = walk.RGB(26, 117, 93)
var ctx, cancel = context.WithCancel(context.Background())

func messageOwner() walk.Form {
	if mainW == nil {
		return nil
	}
	return mainW
}
func notify(title, msg string) { walk.MsgBox(messageOwner(), title, msg, walk.MsgBoxIconInformation) }
func errBox(e error) {
	if e != nil {
		walk.MsgBox(messageOwner(), "未完成", e.Error(), walk.MsgBoxIconError)
	}
}
func act(name string, fn func(), k walk.Key) Action {
	a := Action{Text: name, OnTriggered: fn}
	if k != 0 {
		a.Shortcut = Shortcut{Modifiers: walk.ModControl, Key: k}
	}
	return a
}
func main() {
	runtime.LockOSThread()
	if updateEntry() {
		return
	}
	dir := os.Getenv("FOLIO_HOME")
	if dir == "" {
		dir = filepath.Join(os.Getenv("LOCALAPPDATA"), "FolioTodo")
	}
	mx, me := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr("Local\\FolioTodo-"+engine.Stable(dir)))
	if mx != 0 {
		defer windows.CloseHandle(mx)
	}
	if me == windows.ERROR_ALREADY_EXISTS {
		notify("拾页待办", "这个工作区已经打开。")
		return
	}
	if me != nil {
		errBox(me)
		return
	}
	var e error
	store, e = engine.Open(dir)
	if e != nil {
		errBox(e)
		return
	}
	remote, e = loadRemote()
	if e != nil {
		errBox(fmt.Errorf("同步设置读取失败，已停用同步：%w", e))
		remote = engine.Remote{}
	}
	st := &styler{}
	menus := []MenuItem{Menu{Text: "文件(&F)", Items: []MenuItem{act("导入任务或恢复备份…", importFile, walk.KeyO), act("导出完整备份…", backup, walk.KeyB), Separator{}, act("退出", func() { mainW.Close() }, 0)}}, Menu{Text: "任务(&T)", Items: []MenuItem{act("新增任务", func() { input.SetFocus() }, walk.KeyN), act("编辑详情…", editTask, walk.KeyE), act("完成 / 恢复", toggle, walk.KeyD), act("归档 / 取回", archive, 0), act("切换当前列表的归档视图", func() { showArchive = !showArchive; refreshTasks() }, 0), act("合并冲突：采用选中版本…", resolve, 0)}}, Menu{Text: "列表(&L)", Items: []MenuItem{act("查找销售或列表", func() { find.SetFocus(); find.SetTextSelection(0, -1) }, walk.KeyK), act("新建列表…", func() { editList(false) }, walk.KeyL), act("重命名列表…", func() { editList(true) }, 0)}}, Menu{Text: "同步(&S)", Items: []MenuItem{act("设置 OpenList / WebDAV…", configSync, 0), act("立即同步", syncNow, walk.KeyR)}}, Menu{Text: "帮助(&H)", Items: []MenuItem{act("检查更新…", checkUpdate, walk.KeyU), act("导入与快捷键", func() {
		notify("拾页待办 · Folio", "Ctrl+K 搜索销售，回车切换列表。Ctrl+N 写任务，回车保存。双击任务编辑或换列表。\n\nMicrosoft To Do：先按随包 README 运行导出助手，随后导入 JSON；也支持 .tdl、todo.txt 和 UTF-8 CSV。同步自愿开启；不会访问微软账号或删除云端文件。")
	}, 0)}}}
	e = (MainWindow{AssignTo: &mainW, Title: "拾页待办 · Folio", MinSize: Size{780, 475}, Size: Size{990, 635}, Font: Font{Family: "Microsoft YaHei UI", PointSize: 10}, MenuItems: menus, Background: SolidColorBrush{Color: bg}, Layout: HBox{MarginsZero: true, SpacingZero: true}, Children: []Widget{
		Composite{MinSize: Size{204, 0}, MaxSize: Size{260, 0}, Background: SolidColorBrush{Color: walk.RGB(233, 239, 231)}, Layout: VBox{Margins: Margins{16, 22, 16, 14}, Spacing: 10}, Children: []Widget{Label{Text: "F O L I O   /   拾 页", TextColor: accent, Font: Font{Family: "Microsoft YaHei UI", PointSize: 13, Bold: true}}, Label{Text: "我的列表", TextColor: ink, Font: Font{Family: "Microsoft YaHei UI", PointSize: 19, Bold: true}}, LineEdit{AssignTo: &find, CueBanner: "搜索销售或列表   Ctrl+K", OnTextChanged: func() {
			if !locked {
				refreshLists(false)
			}
		}, OnKeyDown: func(k walk.Key) {
			if k == walk.KeyReturn && len(lists) > 0 {
				sidebar.SetCurrentIndex(0)
				current = lists[0].ID
				refreshTasks()
				input.SetFocus()
			}
		}}, ListBox{AssignTo: &sidebar, Model: []string{}, OnCurrentIndexChanged: func() {
			if locked || sidebar == nil {
				return
			}
			i := sidebar.CurrentIndex()
			if i >= 0 && i < len(lists) {
				current = lists[i].ID
				showArchive = false
				refreshTasks()
			}
		}}, PushButton{Text: "＋ 新建列表", OnClicked: func() { editList(false) }}}},
		Composite{StretchFactor: 4, Background: SolidColorBrush{Color: bg}, Layout: VBox{Margins: Margins{24, 20, 24, 12}, Spacing: 9}, Children: []Widget{Label{Text: "工作台   /   任务", TextColor: accent}, Label{AssignTo: &heading, Text: "收件箱", TextColor: ink, Font: Font{Family: "Microsoft YaHei UI", PointSize: 23, Bold: true}}, Label{AssignTo: &sub, Text: "本地工作区", TextColor: muted}, Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{LineEdit{AssignTo: &input, StretchFactor: 4, CueBanner: "输入待办，按 Enter 添加到当前列表", OnKeyDown: func(k walk.Key) {
			if k == walk.KeyReturn {
				addTask()
			}
		}}, PushButton{Text: "添加", OnClicked: addTask}}}, ListBox{AssignTo: &items, Model: []string{}, ItemStyler: st, OnItemActivated: editTask, OnCurrentIndexChanged: preview}, Label{AssignTo: &detail, Text: "双击任务查看详情", TextColor: muted}, Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{PushButton{Text: "完成 / 恢复", OnClicked: toggle}, PushButton{Text: "编辑…", OnClicked: editTask}, HSpacer{}, PushButton{Text: "导入…", OnClicked: importFile}, PushButton{Text: "同步", OnClicked: syncNow}}}, Label{AssignTo: &status, Text: "本地已就绪　·　未启用云同步", TextColor: muted}}}}}).Create()
	if e != nil {
		errBox(e)
		return
	}
	defer cancel()
	refreshLists(true)
	mainW.Show()
	signalReady()
	input.SetFocus()
	if remote.Base != "" {
		syncNow()
	}
	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				mainW.Synchronize(func() {
					if remote.Base != "" {
						syncNow()
					}
				})
			case <-ctx.Done():
				return
			}
		}
	}()
	mainW.Run()
}
func refreshLists(selectActive bool) {
	if mainW == nil || sidebar == nil || items == nil || locked {
		return
	}
	locked = true
	vs := store.Heads()
	q := strings.ToLower(strings.TrimSpace(find.Text()))
	lists = nil
	var names []string
	for _, v := range vs {
		if v.Kind == "list" && !v.Archived && strings.Contains(strings.ToLower(v.Title), q) {
			lists = append(lists, v)
		}
	}
	sort.SliceStable(lists, func(i, j int) bool { return lists[i].ID == engine.Inbox && lists[j].ID != engine.Inbox })
	sel := -1
	for i, v := range lists {
		n := v.Title
		if v.Conflict {
			n += "  [冲突]"
		}
		names = append(names, n)
		if v.ID == current {
			sel = i
		}
	}
	sidebar.SetModel(names)
	if sel >= 0 {
		sidebar.SetCurrentIndex(sel)
	} else if selectActive && len(lists) > 0 {
		sel = 0
		sidebar.SetCurrentIndex(0)
		current = lists[0].ID
	}
	locked = false
	refreshTasks()
}
func refreshTasks() {
	if items == nil || locked {
		return
	}
	locked = true
	heads := store.Heads()
	var title string
	var names []string
	rows = nil
	pending, done := 0, 0
	for _, v := range heads {
		if v.Kind == "list" && v.ID == current {
			title = v.Title
		}
		if v.Kind == "task" && v.List == current && v.Archived == showArchive {
			rows = append(rows, v)
			names = append(names, v.Title)
			if v.Done {
				done++
			} else {
				pending++
			}
		}
	}
	items.SetModel(names)
	if title == "" {
		title = "收件箱"
	}
	if showArchive {
		title += " · 归档"
	}
	heading.SetText(title)
	sub.SetText(fmt.Sprintf("%d 项待办   ·   %d 项已完成", pending, done))
	locked = false
	preview()
}
func selected() (engine.Versioned, bool) {
	i := items.CurrentIndex()
	if i < 0 || i >= len(rows) {
		return engine.Versioned{}, false
	}
	return rows[i], true
}
func preview() {
	if locked || items == nil || detail == nil {
		return
	}
	v, ok := selected()
	if !ok {
		detail.SetText("双击任务可编辑详情、步骤和所属列表")
		return
	}
	s := strings.Join(strings.Fields(v.Notes), " ")
	if len([]rune(s)) > 65 {
		s = string([]rune(s)[:65]) + "…"
	}
	if s == "" {
		s = "没有备注"
	}
	detail.SetText(s)
}

type styler struct{}

func (*styler) ItemHeightDependsOnWidth() bool { return false }
func (*styler) DefaultItemHeight() int {
	d := 96
	if items != nil {
		d = items.DPI()
	}
	return walk.IntFrom96DPI(50, d)
}
func (s *styler) ItemHeight(i, w int) int { return s.DefaultItemHeight() }
func (*styler) StyleItem(s *walk.ListItemStyle) {
	i := s.Index()
	if i < 0 || i >= len(rows) {
		return
	}
	v := rows[i]
	s.DrawBackground()
	b := s.BoundsPixels()
	d := 96
	if items != nil {
		d = items.DPI()
	}
	dx := func(v int) int { return walk.IntFrom96DPI(v, d) }
	b.X += dx(12)
	b.Width -= dx(22)
	b.Y += dx(3)
	b.Height = dx(23)
	t := "○   " + v.Title
	if v.Done {
		t = "✓   " + v.Title
	}
	s.DrawText(t, b, walk.TextSingleLine|walk.TextVCenter|walk.TextEndEllipsis|walk.TextNoPrefix)
	b.X += dx(22)
	b.Width -= dx(22)
	b.Y += dx(22)
	b.Height = dx(20)
	meta := []string{}
	if v.Conflict {
		meta = append(meta, "冲突副本")
	}
	if v.Done {
		meta = append(meta, "已完成")
	} else {
		meta = append(meta, "待办")
	}
	if v.Due != "" {
		m := v.Due
		if len(m) > 10 && m[4] == '-' {
			m = m[:10]
		}
		meta = append(meta, "截止 "+m)
	}
	if len(v.Steps) > 0 {
		n := 0
		for _, x := range v.Steps {
			if x.Done {
				n++
			}
		}
		meta = append(meta, fmt.Sprintf("步骤 %d/%d", n, len(v.Steps)))
	}
	if len(v.Tags) > 0 {
		meta = append(meta, strings.Join(v.Tags, " / "))
	}
	s.DrawText(strings.Join(meta, "   ·   "), b, walk.TextSingleLine|walk.TextVCenter|walk.TextEndEllipsis|walk.TextNoPrefix)
}
func changed(c engine.Change) {
	if e := store.Save(c); e != nil {
		errBox(e)
		return
	}
	refreshLists(false)
	status.SetText("已保存到本机")
}
func addTask() {
	s := strings.TrimSpace(input.Text())
	if s == "" {
		return
	}
	e := store.Save(engine.Change{Data: engine.Record{ID: engine.ID(), Kind: "task", List: current, Title: s, Created: engine.Now()}})
	if e != nil {
		errBox(e)
		return
	}
	input.SetText("")
	showArchive = false
	refreshTasks()
	status.SetText("已保存到本机")
	input.SetFocus()
}
func toggle() {
	if v, ok := selected(); ok {
		changed(engine.Toggle(v))
	}
}
func archive() {
	if v, ok := selected(); ok {
		c := engine.Edit(v)
		c.Data.Archived = !c.Data.Archived
		changed(c)
	}
}
func resolve() {
	v, ok := selected()
	if !ok || !v.Conflict {
		notify("合并冲突", "先选中标记为「冲突副本」的任务。")
		return
	}
	if walk.MsgBox(mainW, "采用这个版本？", "其他冲突版本将从当前列表收起；历史仍保留在完整备份中。", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
		return
	}
	c := engine.Change{Data: v.Record}
	for _, x := range store.Heads() {
		if x.ID == v.ID {
			c.Parents = append(c.Parents, x.Rev)
		}
	}
	changed(c)
}
func label(t string) Label { return Label{Text: t, TextColor: muted} }
func dialog(title string, widgets []Widget, check func() bool) bool {
	var dlg *walk.Dialog
	var ok, cancel *walk.PushButton
	widgets = append(widgets, Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{HSpacer{}, PushButton{AssignTo: &ok, Text: "确定", OnClicked: func() {
		if check == nil || check() {
			dlg.Accept()
		}
	}}, PushButton{AssignTo: &cancel, Text: "取消", OnClicked: func() { dlg.Cancel() }}}})
	n, e := (Dialog{AssignTo: &dlg, Title: title, DefaultButton: &ok, CancelButton: &cancel, MinSize: Size{455, 0}, Layout: VBox{Margins: Margins{16, 14, 16, 14}, Spacing: 7}, Children: widgets}).Run(mainW)
	if e != nil {
		errBox(e)
	}
	return n == walk.DlgCmdOK
}
func editList(rename bool) {
	var widget *walk.LineEdit
	var v engine.Versioned
	t := "新建销售列表"
	text := ""
	if rename {
		for _, h := range store.Heads() {
			if h.Kind == "list" && h.ID == current {
				v = h
			}
		}
		text = v.Title
		t = "重命名列表"
	}
	s := ""
	if !dialog(t, []Widget{label("列表名称，例如销售姓名"), LineEdit{AssignTo: &widget, Text: text}}, func() bool { s = strings.TrimSpace(widget.Text()); return s != "" }) {
		return
	}
	var c engine.Change
	if rename {
		c = engine.Edit(v)
		c.Data.Title = s
	} else {
		c = engine.Change{Data: engine.Record{ID: engine.ID(), Kind: "list", Title: s}}
	}
	if e := store.Save(c); e != nil {
		errBox(e)
		return
	}
	current = c.Data.ID
	find.SetText("")
	refreshLists(true)
	input.SetFocus()
}
func editTask() {
	v, ok := selected()
	if !ok {
		return
	}
	var title, due, tags, rem *walk.LineEdit
	var notes, steps *walk.TextEdit
	var dest *walk.ComboBox
	ids, names := []string{}, []string{}
	idx := 0
	seen := map[string]bool{}
	for _, x := range store.Heads() {
		if x.Kind == "list" && !seen[x.ID] {
			seen[x.ID] = true
			if x.ID == v.List {
				idx = len(ids)
			}
			ids = append(ids, x.ID)
			names = append(names, x.Title)
		}
	}
	lines := []string{}
	for _, s := range v.Steps {
		mark := "[ ] "
		if s.Done {
			mark = "[x] "
		}
		lines = append(lines, mark+s.Text)
	}
	c := engine.Edit(v)
	fields := []Widget{label("任务标题"), LineEdit{AssignTo: &title, Text: v.Title}, label("所属列表 / 销售"), ComboBox{AssignTo: &dest, Model: names, CurrentIndex: idx}, label("截止日期"), LineEdit{AssignTo: &due, Text: v.Due}, label("提醒时间（仅记录，不弹出通知）"), LineEdit{AssignTo: &rem, Text: v.Reminder}, label("标签（以英文逗号分隔）"), LineEdit{AssignTo: &tags, Text: strings.Join(v.Tags, ", ")}, label("备注"), TextEdit{AssignTo: &notes, Text: v.Notes, VScroll: true, MinSize: Size{0, 65}}, label("步骤：每行一项，[x] 表示完成"), TextEdit{AssignTo: &steps, Text: strings.Join(lines, "\r\n"), VScroll: true, MinSize: Size{0, 55}}}
	if dialog("任务详情", fields, func() bool {
		t := strings.TrimSpace(title.Text())
		i := dest.CurrentIndex()
		if t == "" || i < 0 || i >= len(ids) {
			return false
		}
		c.Data.Title = t
		c.Data.List = ids[i]
		c.Data.Notes = notes.Text()
		c.Data.Due = strings.TrimSpace(due.Text())
		c.Data.Reminder = strings.TrimSpace(rem.Text())
		c.Data.Tags = nil
		for _, s := range strings.Split(tags.Text(), ",") {
			if s = strings.TrimSpace(s); s != "" {
				c.Data.Tags = append(c.Data.Tags, s)
			}
		}
		c.Data.Steps = nil
		for _, s := range strings.Split(steps.Text(), "\n") {
			s = strings.TrimSpace(s)
			done := strings.HasPrefix(s, "[x]")
			s = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(s, "[x]"), "[ ]"))
			if s != "" {
				c.Data.Steps = append(c.Data.Steps, engine.Step{Text: s, Done: done})
			}
		}
		return true
	}) {
		changed(c)
	}
}
func importFile() {
	dlg := new(walk.FileDialog)
	dlg.Title = "导入任务或恢复完整备份"
	dlg.Filter = "待办文件 (*.json;*.tdl;*.xml;*.csv;*.txt)|*.json;*.tdl;*.xml;*.csv;*.txt|所有文件 (*.*)|*.*"
	ok, e := dlg.ShowOpen(mainW)
	if e != nil {
		errBox(e)
		return
	}
	if !ok {
		return
	}
	p, e := store.Plan(dlg.FilePath)
	if e != nil {
		errBox(e)
		return
	}
	msg := fmt.Sprintf("新增 %d 个列表、%d 个任务\n已存在 %d 项，跳过 %d 行。\n\n不会删除或覆盖原有任务。", p.Lists, p.Tasks, p.Duplicate, p.Skipped)
	if p.Blobs != nil {
		msg = fmt.Sprintf("将并入 %d 个新历史记录。已存在 %d 个；不会清空本机。", len(p.Blobs), p.Duplicate)
	}
	if walk.MsgBox(mainW, "导入预览", msg, walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
		return
	}
	if e = store.Import(p); e != nil {
		errBox(e)
		return
	}
	refreshLists(true)
	status.SetText("导入完成 · 原始文件副本已保存在本机")
}
func backup() {
	dlg := new(walk.FileDialog)
	dlg.Title = "导出完整备份（请选择新文件）"
	dlg.Filter = "JSON 备份 (*.json)|*.json"
	dlg.FilePath = "Folio-" + time.Now().Format("20060102-150405") + ".json"
	ok, e := dlg.ShowSave(mainW)
	if e != nil {
		errBox(e)
		return
	}
	if ok {
		p := dlg.FilePath
		if filepath.Ext(p) == "" {
			p += ".json"
		}
		if e = store.Backup(p); e != nil {
			errBox(e)
			return
		}
		status.SetText("完整备份已保存：" + p)
	}
}
func crypt(data []byte, decrypt bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("凭据文件为空")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var e error
	if decrypt {
		e = windows.CryptUnprotectData(&in, nil, nil, 0, nil, 1, &out)
	} else {
		e = windows.CryptProtectData(&in, nil, nil, 0, nil, 1, &out)
	}
	if e != nil {
		return nil, e
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte{}, unsafe.Slice(out.Data, int(out.Size))...), nil
}
func loadRemote() (engine.Remote, error) {
	var r engine.Remote
	b, e := os.ReadFile(filepath.Join(store.Dir, "sync.dpapi"))
	if os.IsNotExist(e) {
		return r, nil
	}
	if e != nil {
		return r, e
	}
	b, e = crypt(b, true)
	if e != nil {
		return r, e
	}
	e = json.Unmarshal(b, &r)
	return r, e
}
func configSync() {
	if syncing || checkingUpdate {
		notify("正在同步", "本次同步结束后再修改设置。")
		return
	}
	var base, user, pwd *walk.LineEdit
	var addr engine.Remote
	if !dialog("OpenList / WebDAV", []Widget{label("已存在的专用目录（清空地址即停用同步）"), LineEdit{AssignTo: &base, Text: remote.Base, CueBanner: "https://你的域名/dav/待办"}, label("用户名"), LineEdit{AssignTo: &user, Text: remote.User}, label("密码 / 应用专用密码"), LineEdit{AssignTo: &pwd, Text: remote.Password, PasswordMode: true}, label("凭据使用 Windows DPAPI 保存；只同步到你指定的目录。")}, func() bool {
		addr = engine.Remote{Base: strings.TrimSpace(base.Text()), User: user.Text(), Password: pwd.Text()}
		if addr.Base != "" {
			if e := addr.Validate(); e != nil {
				errBox(e)
				return false
			}
		}
		return true
	}) {
		return
	}
	p := filepath.Join(store.Dir, "sync.dpapi")
	if addr.Base == "" {
		if e := os.Remove(p); e != nil && !os.IsNotExist(e) {
			errBox(e)
			return
		}
		remote = engine.Remote{}
		status.SetText("仅本地 · 同步已停用")
		return
	}
	b, _ := json.Marshal(addr)
	b, e := crypt(b, false)
	if e == nil {
		e = os.WriteFile(p+".new", b, 0600)
	}
	if e == nil {
		e = os.Rename(p+".new", p)
	}
	if e != nil {
		errBox(e)
		return
	}
	remote = addr
	syncNow()
}
func syncNow() {
	if syncing || checkingUpdate {
		return
	}
	if remote.Base == "" {
		configSync()
		return
	}
	syncing = true
	r := remote
	status.SetText("正在同步… 本地仍可编辑")
	go func() {
		c, stop := context.WithTimeout(ctx, 3*time.Minute)
		defer stop()
		res, e := store.Sync(c, r)
		if ctx.Err() != nil {
			return
		}
		mainW.Synchronize(func() {
			syncing = false
			refreshLists(false)
			if e != nil {
				status.SetText("未同步 · " + e.Error())
				status.SetToolTipText(e.Error())
				return
			}
			status.SetText(fmt.Sprintf("已同步 %s   ·   收到 %d，发送 %d", time.Now().Format("15:04"), res.Pulled, res.Pushed))
		})
	}()
}
