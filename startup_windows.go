//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Startup diagnostics: every init step is appended to gravastar-native.log
// next to the exe (and printed to stdout, visible in the Debug console
// build), so a silent startup failure still leaves evidence Bavi can send.
var (
	startupMu   sync.Mutex
	startupFile *os.File
	startupPath string
)

func initStartupLog() {
	exe, err := os.Executable()
	dir := "."
	if err == nil {
		dir = filepath.Dir(exe)
	}
	startupPath = filepath.Join(dir, "gravastar-native.log")
	f, err := os.OpenFile(startupPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err == nil {
		startupFile = f
	}
	startupLogf("=== GravaStar K98 Pro native app starting (pid %d, exe %s) ===", os.Getpid(), exe)
	if err != nil {
		startupLogf("WARNING: could not open log file %s: %v", startupPath, err)
	}
}

func startupLogf(format string, args ...interface{}) {
	line := fmt.Sprintf("[%s] %s", time.Now().Format("2006-01-02 15:04:05.000"), fmt.Sprintf(format, args...))
	fmt.Println(line)
	startupMu.Lock()
	defer startupMu.Unlock()
	if startupFile != nil {
		fmt.Fprintln(startupFile, line)
		startupFile.Sync()
	}
}

var (
	user32          = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW = user32.NewProc("MessageBoxW")
)

// messageBox shows a native Win32 message box without depending on walk,
// so it still works if walk initialization itself is what failed.
func messageBox(title, text string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10) // MB_ICONERROR
}

// guardStartup recovers a startup panic, records it with a stack trace in
// the log file, and shows it in a MessageBox instead of vanishing silently
// (the GUI subsystem has no console to print panics to).
func guardStartup() {
	if r := recover(); r != nil {
		stack := string(debug.Stack())
		startupLogf("PANIC during startup: %v\n%s", r, stack)
		messageBox("GravaStar K98 Pro — startup error",
			fmt.Sprintf("The app failed to start:\n\n%v\n\nDetails were written to:\n%s\n\nPlease send that log file.", r, startupPath))
		os.Exit(1)
	}
}
