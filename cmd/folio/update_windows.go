// SPDX-License-Identifier: MPL-2.0
package main

import (
	"crypto/sha256"
	"fmt"
	"folio/internal/updater"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"golang.org/x/sys/windows"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

var checkingUpdate bool
var startedEvent windows.Handle

func gateName(exe string) *uint16 {
	p, _ := filepath.EvalSymlinks(exe)
	if p == "" {
		p = exe
	}
	return windows.StringToUTF16Ptr(fmt.Sprintf("Local\\Folio-Install-%x", sha256.Sum256([]byte(strings.ToLower(filepath.Clean(p))))))
}
func num(h windows.Handle) string    { return strconv.FormatUint(uint64(h), 10) }
func handle(s string) windows.Handle { n, _ := strconv.ParseUint(s, 10, 64); return windows.Handle(n) }
func inherited(c *exec.Cmd, hs ...windows.Handle) error {
	var a []syscall.Handle
	for _, h := range hs {
		if e := windows.SetHandleInformation(h, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); e != nil {
			return e
		}
		a = append(a, syscall.Handle(h))
	}
	c.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: a}
	return c.Start()
}
func event() (windows.Handle, error) { return windows.CreateEvent(nil, 1, 0, nil) }
func signalReady() {
	if startedEvent != 0 {
		if status != nil {
			status.SetText("更新完成 · 当前版本 " + updater.Current)
		}
		windows.SetEvent(startedEvent)
		windows.CloseHandle(startedEvent)
		startedEvent = 0
	}
}
func updateEntry() bool {
	args := os.Args
	exe, e := os.Executable()
	if e != nil {
		errBox(e)
		return true
	}
	if len(args) == 9 && args[1] == "--folio-install" {
		e = installer(exe, args[2], args[3], args[4], handle(args[5]), handle(args[6]), handle(args[7]), args[8])
		if e != nil {
			errBox(e)
		}
		return true
	}
	if len(args) == 7 && args[1] == "--folio-updated" {
		cmp, e := updater.Compare(args[3], updater.Current)
		if e != nil || cmp != 0 {
			return true
		}
		parent, cleanupDir, hash := handle(args[4]), args[5], args[6]
		// Only remove the exact helper we just replaced, after it exits.
		if strings.EqualFold(filepath.Dir(cleanupDir), filepath.Dir(exe)) && strings.HasPrefix(filepath.Base(cleanupDir), ".folio-update-") && parent != 0 {
			go func() {
				defer windows.CloseHandle(parent)
				if state, _ := windows.WaitForSingleObject(parent, 90000); state == windows.WAIT_OBJECT_0 {
					helper := filepath.Join(cleanupDir, "installer.exe")
					if h, e := filehash(helper); e == nil && h == hash {
						os.Remove(helper)
						os.Remove(cleanupDir)
					}
				}
			}()
		}
		startedEvent = handle(args[2])
		return false
	}
	h, e := windows.OpenMutex(windows.SYNCHRONIZE, false, gateName(exe))
	if e == nil {
		windows.CloseHandle(h)
		notify("正在安装更新", "请等待安装窗口完成，不必重复打开。")
		return true
	}
	if e != windows.ERROR_FILE_NOT_FOUND {
		errBox(e)
		return true
	}
	return false
}
func checkUpdate() {
	if checkingUpdate {
		return
	}
	if syncing {
		notify("检查更新", "请等当前同步完成再检查。")
		return
	}
	checkingUpdate = true
	status.SetText("正在向 GitHub 查询正式版…")
	go func() {
		p, e := updater.Latest(ctx)
		mainW.Synchronize(func() {
			if e != nil || p.URL == "" {
				checkingUpdate = false
				if e != nil {
					status.SetText("检查更新：" + e.Error())
					errBox(e)
				} else {
					status.SetText("已是最新版 " + updater.Current)
					notify("检查更新", "当前已是最新版 "+updater.Current)
				}
				return
			}
			if walk.MsgBox(mainW, "发现更新 "+p.Version, fmt.Sprintf("当前 %s，下载 %.1f MiB。现在下载并安装吗？安装后会重新打开，任务和设置不变。", updater.Current, float64(p.Size)/(1<<20)), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
				checkingUpdate = false
				status.SetText("未安装更新")
				return
			}
			go stageInstall(p)
		})
	}()
}
func failStage(e error) {
	mainW.Synchronize(func() { checkingUpdate = false; status.SetText("未安装更新"); errBox(e) })
}
func filehash(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return fmt.Sprintf("%x", h.Sum(nil)), e
}
func copyFile(from, to string) error {
	x, e := os.Open(from)
	if e != nil {
		return e
	}
	defer x.Close()
	f, e := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if e != nil {
		return e
	}
	_, e = io.Copy(f, x)
	if e == nil {
		e = f.Sync()
	}
	c := f.Close()
	if e == nil {
		e = c
	}
	return e
}
func stageInstall(p updater.Package) {
	exe, e := os.Executable()
	if e != nil {
		failStage(e)
		return
	}
	if !strings.EqualFold(filepath.Base(exe), "Folio.exe") {
		failStage(fmt.Errorf("请保留程序文件名 Folio.exe 再更新"))
		return
	}
	dir, e := os.MkdirTemp(filepath.Dir(exe), ".folio-update-")
	if e != nil {
		failStage(fmt.Errorf("安装目录不可写：%w", e))
		return
	}
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(dir)
		}
	}()
	payload := filepath.Join(dir, "incoming.exe")
	dest := filepath.Join(dir, "installer.exe")
	last := -1
	e = updater.Download(ctx, p, payload, func(done, total int64) {
		n := int(done * 100 / total)
		if n != last {
			last = n
			mainW.Synchronize(func() { status.SetText(fmt.Sprintf("正在下载更新：%d%% (%d / %d 字节)", n, done, total)) })
		}
	})
	if e == nil {
		e = copyFile(exe, dest)
	}
	if e != nil {
		failStage(e)
		return
	}
	g, e := windows.CreateMutex(nil, false, gateName(exe))
	if g != 0 {
		defer windows.CloseHandle(g)
	}
	if e != nil {
		failStage(e)
		return
	}
	parent, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(os.Getpid()))
	if e != nil {
		failStage(e)
		return
	}
	defer windows.CloseHandle(parent)
	ready, e := event()
	if e != nil {
		failStage(e)
		return
	}
	defer windows.CloseHandle(ready)
	c := exec.Command(dest, "--folio-install", exe, payload, p.Hash, num(parent), num(g), num(ready), p.Version)
	if e = inherited(c, parent, g, ready); e != nil {
		failStage(e)
		return
	}
	state, e := windows.WaitForSingleObject(ready, 18000)
	if e != nil || state != windows.WAIT_OBJECT_0 {
		c.Process.Kill()
		c.Wait()
		failStage(fmt.Errorf("安装窗口未就绪，原程序保留"))
		return
	}
	c.Process.Release()
	cleanup = false
	mainW.Synchronize(func() { mainW.Close() })
}
func replaceFile(from, to string) error {
	x, e := windows.UTF16PtrFromString(from)
	if e != nil {
		return e
	}
	y, e := windows.UTF16PtrFromString(to)
	if e != nil {
		return e
	}
	return windows.MoveFileEx(x, y, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
func installer(self, target, payload, digest string, parent, gate, ready windows.Handle, version string) error {
	dir := filepath.Dir(self)
	if !strings.HasPrefix(filepath.Base(dir), ".folio-update-") || !strings.EqualFold(filepath.Base(self), "installer.exe") || !strings.EqualFold(target, filepath.Join(filepath.Dir(dir), "Folio.exe")) || !strings.EqualFold(payload, filepath.Join(dir, "incoming.exe")) {
		return fmt.Errorf("安装路径无效")
	}
	a, e := filehash(self)
	if e != nil {
		return e
	}
	b, e := filehash(target)
	if e != nil || a != b {
		return fmt.Errorf("旧程序或安装助手不匹配")
	}
	if cmp, e := updater.Compare(version, updater.Current); e != nil || cmp <= 0 {
		return fmt.Errorf("拒绝非升级版本")
	}
	if parent == 0 || gate == 0 || ready == 0 {
		return fmt.Errorf("缺少升级会话")
	}
	defer windows.CloseHandle(parent)
	defer windows.CloseHandle(gate)
	defer windows.CloseHandle(ready)
	var window *walk.MainWindow
	var note *walk.Label
	var bar *walk.ProgressBar
	busy := true
	e = (MainWindow{AssignTo: &window, Title: "Folio · 安装更新 " + version, Size: Size{470, 160}, Layout: VBox{}, Children: []Widget{Label{AssignTo: &note, Text: "等待原程序退出…"}, ProgressBar{AssignTo: &bar, MinValue: 0, MaxValue: 4}}}).Create()
	if e != nil {
		return e
	}
	window.Closing().Attach(func(cancel *bool, reason walk.CloseReason) { *cancel = busy })
	window.Show()
	if e = windows.SetEvent(ready); e != nil {
		return e
	}
	go func() {
		step := func(i int, s string) { window.Synchronize(func() { bar.SetValue(i); note.SetText(s) }) }
		er := func() error {
			state, e := windows.WaitForSingleObject(parent, 30000)
			if e != nil || state != windows.WAIT_OBJECT_0 {
				return fmt.Errorf("原程序未退出，未替换")
			}
			step(1, "原程序已退出，复核文件并备份…")
			b, e := filehash(payload)
			if e != nil || b != digest {
				return fmt.Errorf("下载文件复核失败，未替换")
			}
			old := filepath.Join(dir, "rollback.exe")
			if e = copyFile(target, old); e != nil {
				return e
			}
			if h, er := filehash(old); er != nil || h != a {
				return fmt.Errorf("原版本备份复核失败")
			}
			step(2, "备份已验证，正在替换程序…")
			if e = replaceFile(payload, target); e != nil {
				return fmt.Errorf("替换失败，原程序未改动：%w", e)
			}
			rollback := func(cause error) error {
				if e := replaceFile(old, target); e != nil {
					return fmt.Errorf("%v；无法自动还原，请关闭所有 Folio，手动把 %s 复制回 %s：%w", cause, old, target, e)
				}
				return fmt.Errorf("%v；已回滚，关闭安装窗口后可重新打开。", cause)
			}
			step(3, "程序已替换，验证新窗口能否打开…")
			ok, e := event()
			if e != nil {
				return rollback(e)
			}
			defer windows.CloseHandle(ok)
			helper, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(os.Getpid()))
			if e != nil {
				return rollback(e)
			}
			defer windows.CloseHandle(helper)
			cmd := exec.Command(target, "--folio-updated", num(ok), version, num(helper), dir, a)
			if e = inherited(cmd, ok, helper); e != nil {
				return rollback(e)
			}
			proc, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(cmd.Process.Pid))
			if e != nil {
				cmd.Process.Kill()
				cmd.Wait()
				return rollback(e)
			}
			defer windows.CloseHandle(proc)
			state, e = windows.WaitForMultipleObjects([]windows.Handle{ok, proc}, false, 30000)
			if e != nil || state != windows.WAIT_OBJECT_0 {
				cmd.Process.Kill()
				cmd.Wait()
				return rollback(fmt.Errorf("新版未能打开主窗口"))
			}
			cmd.Process.Release()
			step(4, "更新已完成，新版本已打开。")
			os.Remove(old)
			return nil
		}()
		window.Synchronize(func() {
			busy = false
			if er != nil {
				walk.MsgBox(window, "更新未完成", er.Error(), walk.MsgBoxIconError)
			}
			window.Close()
		})
	}()
	window.Run()
	return nil
}
