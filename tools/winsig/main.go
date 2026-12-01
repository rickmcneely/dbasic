//go:build windows

// winsig is a test helper for tools/verify.sh. It starts a program in its
// own process group, sends it CTRL_BREAK (which Go delivers as os.Interrupt,
// the nearest thing Windows has to SIGINT), and reports whether the program
// then ended by itself and what it left in the named files.
//
//	winsig [-noconsole | -close] program [file ...]
//
// The program is given the console for its input and output, as when a
// person starts it; -noconsole leaves its input unconnected instead, the
// case in which Bubble Tea cannot shut its input reader down. -close tests
// the other way Windows ends a console program: its window being closed.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func main() {
	args := os.Args[1:]
	console, closeWindow := true, false
	for len(args) > 0 && (args[0] == "-noconsole" || args[0] == "-close") {
		if args[0] == "-close" {
			closeWindow = true
		} else {
			console = false
		}
		args = args[1:]
	}
	if len(args) == 0 {
		fmt.Println("usage: winsig [-noconsole | -close] program [file ...]")
		os.Exit(2)
	}
	if closeWindow {
		closeConsole(args)
		return
	}
	cmd := exec.Command(args[0])
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	cmd.Stderr = os.Stderr
	// Give the program the console itself, as when a person starts it.
	in, ierr := os.OpenFile("CONIN$", os.O_RDWR, 0)
	out, oerr := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if console && ierr == nil && oerr == nil {
		cmd.Stdin, cmd.Stdout = in, out
	}
	if err := cmd.Start(); err != nil {
		fmt.Println("start:", err)
		os.Exit(2)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		fmt.Println("exited before the signal:", err)
		os.Exit(2)
	case <-time.After(3 * time.Second):
	}
	k := syscall.NewLazyDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent")
	r, _, e := k.Call(1 /* CTRL_BREAK_EVENT */, uintptr(cmd.Process.Pid))
	fmt.Println("ctrl-break sent:", r != 0, e)
	select {
	case err := <-done:
		fmt.Println("exited after the signal:", err)
	case <-time.After(8 * time.Second):
		fmt.Println("STILL RUNNING")
		cmd.Process.Kill()
	}
	report(args[1:])
}

func report(files []string) {
	for _, f := range files {
		b, err := os.ReadFile(f)
		fmt.Printf("%s: %q %v\n", f, string(b), err)
	}
}

// closeConsole starts the program in a console window of its own — hidden,
// so nothing appears on the desktop — and then closes that window, as the
// X in its corner does. Windows tells the program with CTRL_CLOSE_EVENT,
// which Go delivers as SIGTERM, and ends it a few seconds later whatever it
// is doing.
func closeConsole(args []string) {
	cmd := exec.Command(args[0])
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x10 /* CREATE_NEW_CONSOLE */, HideWindow: true}
	if err := cmd.Start(); err != nil {
		fmt.Println("start:", err)
		os.Exit(2)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		fmt.Println("exited before the close:", err)
		os.Exit(2)
	case <-time.After(3 * time.Second):
	}
	// The window belongs to the program's console: join that console for a
	// moment to ask which window it is, and leave again before closing it,
	// or this helper would be told to end as well.
	k32 := syscall.NewLazyDLL("kernel32.dll")
	k32.NewProc("FreeConsole").Call()
	r, _, e := k32.NewProc("AttachConsole").Call(uintptr(cmd.Process.Pid))
	hwnd, _, _ := k32.NewProc("GetConsoleWindow").Call()
	k32.NewProc("FreeConsole").Call()
	fmt.Println("console window found:", r != 0 && hwnd != 0, e)
	if hwnd != 0 {
		p, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("PostMessageW").Call(hwnd, 0x10 /* WM_CLOSE */, 0, 0)
		fmt.Println("window closed:", p != 0)
	}
	select {
	case err := <-done:
		fmt.Println("exited after the close:", err)
	case <-time.After(12 * time.Second):
		fmt.Println("STILL RUNNING")
		cmd.Process.Kill()
	}
	report(args[1:])
}
