// SPDX-License-Identifier: MPL-2.0
package main

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsAtomicReplacementAndRollback(t *testing.T) {
	d := t.TempDir()
	target := filepath.Join(d, "Folio.exe")
	incoming := filepath.Join(d, "incoming")
	backup := filepath.Join(d, "backup")
	if e := os.WriteFile(target, []byte("old"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(incoming, []byte("new"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := copyFile(target, backup); e != nil {
		t.Fatal(e)
	}
	if e := replaceFile(incoming, target); e != nil {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(target); string(b) != "new" {
		t.Fatal("replacement")
	}
	if e := replaceFile(backup, target); e != nil {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(target); string(b) != "old" {
		t.Fatal("rollback")
	}
	if e := replaceFile(incoming, target); e == nil {
		t.Fatal("missing incoming")
	}
	if b, _ := os.ReadFile(target); string(b) != "old" {
		t.Fatal("damaged original")
	}
}
func TestUpdateGuard(t *testing.T) {
	f, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	h, e := windows.CreateMutex(nil, false, gateName(f))
	if e != nil {
		t.Fatal(e)
	}
	defer windows.CloseHandle(h)
	h2, e := windows.OpenMutex(windows.SYNCHRONIZE, false, gateName(f))
	if e != nil {
		t.Fatal(e)
	}
	windows.CloseHandle(h2)
	if e := installer(f, filepath.Join(t.TempDir(), "Folio.exe"), "arbitrary", "invalid", 0, 0, 0, "v0.1.2"); e == nil {
		t.Fatal("arbitrary install path allowed")
	}
}

func TestPreWindowMessageOwner(t *testing.T) {
	if messageOwner() != nil {
		t.Fatal("pre-window message owner must be nil interface")
	}
}
