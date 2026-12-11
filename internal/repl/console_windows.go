//go:build windows

package repl

import (
	"io"
	"os"
	"syscall"
)

const (
	enableProcessedInput            = 0x0001
	enableLineInput                 = 0x0002
	enableEchoInput                 = 0x0004
	enableVirtualTerminalInput      = 0x0200
	enableVirtualTerminalProcessing = 0x0004

	cookedInputMask = enableProcessedInput | enableLineInput | enableEchoInput
)

var (
	modKernel32        = syscall.NewLazyDLL("kernel32.dll")
	procSetConsoleMode = modKernel32.NewProc("SetConsoleMode")
)

type savedConsoleHandle struct {
	handle   syscall.Handle
	origMode uint32
}

type consoleState struct {
	inHandle   syscall.Handle
	origInMode uint32
	hasIn      bool
	outSaved   []savedConsoleHandle
}

// cookedInputMode computes a Windows console input mode that supports interactive
// line editing, local echo, Ctrl+C processing, and CR->CRLF translation for bufio line reads.
func cookedInputMode(mode uint32) uint32 {
	return (mode | cookedInputMask) &^ enableVirtualTerminalInput
}

func setConsoleMode(h syscall.Handle, mode uint32) error {
	r1, _, err := procSetConsoleMode.Call(uintptr(h), uintptr(mode))
	if r1 == 0 {
		if err != nil && err != syscall.Errno(0) {
			return err
		}
		return syscall.EINVAL
	}
	return nil
}

func prepareConsole(in io.Reader, out, errOut io.Writer, noColor bool) *consoleState {
	cs := &consoleState{}

	if f, ok := in.(*os.File); ok && f != nil {
		h := syscall.Handle(f.Fd())
		var mode uint32
		if err := syscall.GetConsoleMode(h, &mode); err == nil {
			cs.inHandle = h
			cs.origInMode = mode
			cs.hasIn = true
			cs.EnsureInputMode()
		}
	}

	if !noColor {
		seen := make(map[syscall.Handle]struct{}, 2)
		for _, w := range []io.Writer{out, errOut} {
			f, ok := w.(*os.File)
			if !ok || f == nil {
				continue
			}
			h := syscall.Handle(f.Fd())
			if _, dup := seen[h]; dup {
				continue
			}
			seen[h] = struct{}{}
			var mode uint32
			if err := syscall.GetConsoleMode(h, &mode); err != nil {
				continue
			}
			if mode&enableVirtualTerminalProcessing == 0 {
				if err := setConsoleMode(h, mode|enableVirtualTerminalProcessing); err == nil {
					cs.outSaved = append(cs.outSaved, savedConsoleHandle{handle: h, origMode: mode})
				}
			}
		}
	}

	return cs
}

// EnsureInputMode guarantees the Windows console stdin handle is in cooked line-input mode
// before prompting, recovering from raw/VT/no-echo modes inherited at startup or left by child tools.
func (c *consoleState) EnsureInputMode() {
	if c == nil || !c.hasIn {
		return
	}
	var cur uint32
	if err := syscall.GetConsoleMode(c.inHandle, &cur); err != nil {
		return
	}
	desired := cookedInputMode(cur)
	if desired == cur {
		return
	}
	if err := setConsoleMode(c.inHandle, desired); err != nil {
		_ = setConsoleMode(c.inHandle, cookedInputMask)
	}
}

// Restore restores output console modes we modified and restores stdin's original mode
// when it was already a usable cooked console mode.
func (c *consoleState) Restore() {
	if c == nil {
		return
	}
	for _, s := range c.outSaved {
		_ = setConsoleMode(s.handle, s.origMode)
	}
	if c.hasIn && c.origInMode&cookedInputMask == cookedInputMask {
		_ = setConsoleMode(c.inHandle, c.origInMode)
	}
}
