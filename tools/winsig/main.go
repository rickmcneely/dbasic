//go:build windows

// winsig is a test helper for tools/verify.sh. It starts a program in its
// own process group, sends it CTRL_BREAK (which Go delivers as os.Interrupt,
// the nearest thing Windows has to SIGINT), and reports whether the program
// then ended by itself and what it left in the named files.
//
//	winsig [-noconsole] program [file ...]
//
// The program is given the console for its input and output, as when a
// person starts it; -noconsole leaves its input unconnected instead, the
// case in which Bubble Tea cannot shut its input reader down.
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
	console := true
	if len(args) > 0 && args[0] == "-noconsole" {
		console, args = false, args[1:]
	}
	if len(args) == 0 {
		fmt.Println("usage: winsig [-noconsole] program [file ...]")
		os.Exit(2)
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
	for _, f := range args[1:] {
		b, err := os.ReadFile(f)
		fmt.Printf("%s: %q %v\n", f, string(b), err)
	}
}
