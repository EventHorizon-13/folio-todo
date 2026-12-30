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
	"strings"
	"time"
	"unsafe"
)

var mainW *walk.MainWindow
var sidebar, items *walk.ListBox
var input, find *walk.LineEdit
var status *walk.Label
var lists, rows []engine.Versioned
var current = engine.ViewToday
var targetList = engine.Inbox
var schedule engine.SyncSchedule
var locked, showArchive, syncing bool
var store *engine.Store
var remote engine.Remote
var bg, ink, muted, accent walk.Color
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
	if e = createWorkspace(); e != nil {
		errBox(e)
		return
	}
	defer cancel()
	refreshLists(true)
	mainW.Show()
	styleTitle(mainW)
	responsive()
	signalReady()
	input.SetFocus()
	schedule.Configure(time.Now(), remote.Base != "")
	if schedule.Enabled {
		runSync()
	}
	startWorkspaceWatch()
	mainW.Activating().Attach(func() { schedule.Wake(time.Now()); tryAutoSync(); checkSystemTheme() })
	mainW.Run()
}

func refreshLists(selectActive bool) {
	if mainW == nil || sidebar == nil || items == nil || locked {
		return
	}
	locked = true
	vs := store.Heads()
	q := queryFilter()
	lists = nil
	navRows = nil
	for _, v := range smartRows {
		if q == "" || strings.Contains(strings.ToLower(v.title), q) {
			navRows = append(navRows, v)
		}
	}
	for _, v := range vs {
		if v.Kind == "list" && !v.Archived {
			lists = append(lists, v)
		}
	}
	// Inbox first, then the existing sorted sales lists.
	for _, v := range lists {
		if v.ID == engine.Inbox && strings.Contains(strings.ToLower(v.Title), q) {
			navRows = append(navRows, navRow{v.ID, v.Title, "inbox"})
		}
	}
	for _, v := range lists {
		if v.ID != engine.Inbox && strings.Contains(strings.ToLower(v.Title), q) {
			name := v.Title
			if v.Conflict {
				name += " · 冲突"
			}
			navRows = append(navRows, navRow{v.ID, name, "list"})
		}
	}
	navNames := make([]string, len(navRows))
	sel := -1
	for i, v := range navRows {
		navNames[i] = v.title
		if v.id == current {
			sel = i
		}
	}
	sidebar.SetModel(navNames)
	if sel >= 0 {
		sidebar.SetCurrentIndex(sel)
	} else if selectActive && len(navRows) > 0 && q == "" {
		current = navRows[0].id
		sidebar.SetCurrentIndex(0)
	}
	locked = false
	refreshTasks()
}

func refreshTasks() {
	if items == nil || locked {
		return
	}
	var keep string
	if v, ok := selected(); ok {
		keep = v.ID
	}
	locked = true
	heads := store.Heads()
	listNames = map[string]string{}
	for _, v := range heads {
		if v.Kind == "list" {
			listNames[v.ID] = v.Title
		}
	}
	viewTitle = displayTitle(current)
	if showArchive {
		viewTitle += " · 归档"
	}
	today := engine.DateKey(time.Now())
	rows = nil
	names := []string{}
	pending, done := 0, 0
	keepIndex := -1
	for _, v := range heads {
		if engine.InView(v.Record, current, today, showArchive) {
			if v.ID == keep {
				keepIndex = len(rows)
			}
			rows = append(rows, v)
			names = append(names, v.Title)
			if v.Done {
				done++
			} else {
				pending++
			}
		}
	}
	if current == engine.ViewToday {
		viewSubtitle = dayLabel(time.Now())
	} else {
		viewSubtitle = fmt.Sprintf("%d 项待办  ·  %d 项已完成", pending, done)
	}
	items.SetModel(names)
	if keepIndex >= 0 {
		items.SetCurrentIndex(keepIndex)
	}
	locked = false
	if emptyState != nil {
		emptyState.SetVisible(len(rows) == 0)
		items.SetVisible(len(rows) != 0)
	}
	if header != nil {
		header.Invalidate()
	}
	if targetButton != nil {
		targetButton.SetVisible(engine.IsSmart(current))
		targetButton.Invalidate()
	}
	if sidebar != nil {
		sidebar.Invalidate()
	}
	responsive()
	preview()
}

func selected() (engine.Versioned, bool) {
	if items == nil {
		return engine.Versioned{}, false
	}
	i := items.CurrentIndex()
	if i < 0 || i >= len(rows) {
		return engine.Versioned{}, false
	}
	return rows[i], true
}
func preview() {
	if items != nil && !locked {
		items.Invalidate()
	}
}

func changed(c engine.Change) {
	if e := store.Save(c); e != nil {
		errBox(e)
		return
	}
	refreshLists(false)
	localChanged()
}
func addTask() {
	if inputHint {
		return
	}
	s := strings.TrimSpace(input.Text())
	if s == "" {
		return
	}
	e := store.Save(engine.Change{Data: engine.Record{ID: engine.ID(), Kind: "task", List: destination(), Title: s, Created: engine.Now(), Day: newTaskDay(), Priority: newTaskPriority(), Due: newTaskDue()}})
	if e != nil {
		errBox(e)
		return
	}
	input.SetText("")
	showArchive = false
	refreshTasks()
	localChanged()
	input.SetFocus()
}
func starTask() {
	if v, ok := selected(); ok {
		changed(engine.Star(v))
	}
}
func dayTask() {
	if v, ok := selected(); ok {
		changed(engine.SetMyDay(v, engine.DateKey(time.Now())))
	}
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
	e := (Dialog{AssignTo: &dlg, Title: title, DefaultButton: &ok, CancelButton: &cancel, MinSize: Size{400, 0}, Font: Font{Family: "Microsoft YaHei UI", PointSize: 10}, Layout: VBox{Margins: Margins{20, 18, 20, 18}, Spacing: 9}, Children: widgets}).Create(mainW)
	if e != nil {
		errBox(e)
		return false
	}
	styleDialog(dlg)
	return dlg.Run() == walk.DlgCmdOK
}
func editList(rename bool) {
	if rename && engine.IsSmart(current) {
		return
	}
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
	targetList = current
	findHint = false
	find.SetText("")
	refreshLists(true)
	localChanged()
	closeNarrowNav()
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
	if engine.IsSmart(current) && len(rows) == 0 {
		current = engine.ViewAll
		refreshLists(true)
	}
	localChanged()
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
		schedule.Configure(time.Now(), false)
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
	schedule.Configure(time.Now(), true)
	runSync()
}
func syncNow() {
	if syncing || checkingUpdate {
		return
	}
	if remote.Base == "" {
		configSync()
		return
	}
	runSync()
}
func tryAutoSync() {
	if !checkingUpdate && schedule.Ready(time.Now()) {
		runSync()
	}
}
func localChanged() {
	schedule.Changed(time.Now())
	if remote.Base != "" {
		status.SetText("已保存 · 等待同步")
	} else {
		status.SetText("已保存到本机")
	}
}
func runSync() {
	if syncing || checkingUpdate || remote.Base == "" || !schedule.Begin(time.Now()) {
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
			schedule.Finish(time.Now(), e == nil)
			// A pure upload/retry only changes the sync indicator. Rebasing every
			// native list model can interrupt an in-progress entry when the sync
			// result arrives. Refresh only when new remote records were accepted.
			if res.Pulled > 0 {
				wasTyping := input.Focused()
				refreshLists(false)
				if wasTyping && taskPanel.Visible() {
					input.SetFocus()
				}
			}
			if e != nil {
				status.SetText("离线或连接失败 · 将自动重试")
				status.SetToolTipText(e.Error())
				return
			}
			status.SetToolTipText(fmt.Sprintf("最近同步：收到 %d，发送 %d", res.Pulled, res.Pushed))
			if schedule.Dirty {
				status.SetText("已保存 · 等待下一次同步")
			} else {
				status.SetText("自动同步 · " + time.Now().Format("15:04"))
			}
		})
	}()
}
