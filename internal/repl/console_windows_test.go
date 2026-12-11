//go:build windows

package repl

import (
	"bytes"
	"context"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"coder/internal/bootstrap"
	"coder/internal/config"
)

func TestCookedInputMode(t *testing.T) {
	cases := []struct {
		name string
		in   uint32
		want uint32
	}{
		{name: "raw zero", in: 0x0000, want: 0x0007},
		{name: "vt input only", in: 0x0200, want: 0x0007},
		{name: "no line or echo", in: 0x01f1, want: 0x01f7},
		{name: "no echo", in: 0x01f3, want: 0x01f7},
		{name: "no processed input", in: 0x0006, want: 0x0007},
		{name: "cooked with vt input", in: 0x03f7, want: 0x01f7},
		{name: "already cooked", in: 0x01f7, want: 0x01f7},
	}
	for _, tc := range cases {
		if got := cookedInputMode(tc.in); got != tc.want {
			t.Errorf("%s: cookedInputMode(%#x) = %#x, want %#x", tc.name, tc.in, got, tc.want)
		}
	}
}

// TestREPLConsoleHelperProcess is invoked inside a real Windows ConPTY by
// TestREPLRecoversFromRawConsoleModeOnStartup.
func TestREPLConsoleHelperProcess(t *testing.T) {
	rawMode := os.Getenv("CODER_TEST_CONSOLE_MODE")
	if rawMode == "" {
		return
	}
	modeVal, err := strconv.ParseUint(rawMode, 0, 32)
	if err != nil {
		t.Fatalf("parse mode %q: %v", rawMode, err)
	}

	hIn := syscall.Handle(os.Stdin.Fd())
	if err := setConsoleMode(hIn, uint32(modeVal)); err != nil {
		t.Fatalf("SetConsoleMode(%#x): %v", modeVal, err)
	}

	ws := t.TempDir()
	home := t.TempDir()
	rt, err := bootstrap.Build(bootstrap.Options{
		WorkspaceDir:   ws,
		UserHome:       home,
		CustomProvider: &mockREPLProvider{},
		Interactive:    config.Bool(true),
	})
	if err != nil {
		t.Fatalf("bootstrap.Build: %v", err)
	}
	defer func() { _ = rt.Close() }()

	if err := Run(context.Background(), rt, Options{
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		NoColor: true,
		Version: "test",
	}); err != nil {
		t.Fatalf("repl.Run: %v", err)
	}
}

func TestREPLRecoversFromRawConsoleModeOnStartup(t *testing.T) {
	procCreatePseudoConsole := modKernel32.NewProc("CreatePseudoConsole")
	procClosePseudoConsole := modKernel32.NewProc("ClosePseudoConsole")
	procInitAttrList := modKernel32.NewProc("InitializeProcThreadAttributeList")
	procUpdateAttr := modKernel32.NewProc("UpdateProcThreadAttribute")
	procDeleteAttrList := modKernel32.NewProc("DeleteProcThreadAttributeList")
	if err := procCreatePseudoConsole.Find(); err != nil {
		t.Skip("CreatePseudoConsole unavailable on this Windows version")
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	type startupInfoEx struct {
		si            syscall.StartupInfo
		attributeList unsafe.Pointer
	}

	const (
		procThreadAttributePseudoConsole = 0x00020016
		extendedStartupInfoPresent       = 0x00080000
		startfUseStdHandles              = 0x00000100
	)

	runConPTYCase := func(t *testing.T, modeHex string) {
		t.Helper()

		var inR, inW, outR, outW syscall.Handle
		if err := syscall.CreatePipe(&inR, &inW, nil, 0); err != nil {
			t.Fatalf("CreatePipe in: %v", err)
		}
		defer syscall.CloseHandle(inW)
		if err := syscall.CreatePipe(&outR, &outW, nil, 0); err != nil {
			syscall.CloseHandle(inR)
			t.Fatalf("CreatePipe out: %v", err)
		}
		defer syscall.CloseHandle(outR)

		// COORD{X: 120, Y: 30} packed into a uint32 (low 16 bits X, high 16 bits Y).
		size := uintptr(120 | (30 << 16))
		var hPC uintptr
		hr, _, _ := procCreatePseudoConsole.Call(size, uintptr(inR), uintptr(outW), 0, uintptr(unsafe.Pointer(&hPC)))
		if hr != 0 {
			syscall.CloseHandle(inR)
			syscall.CloseHandle(outW)
			t.Fatalf("CreatePseudoConsole failed: 0x%x", hr)
		}
		closedPC := false
		closePC := func() {
			if !closedPC {
				closedPC = true
				procClosePseudoConsole.Call(hPC)
			}
		}
		defer closePC()

		var attrSize uintptr
		procInitAttrList.Call(0, 1, 0, uintptr(unsafe.Pointer(&attrSize)))
		attrBuf := make([]byte, attrSize)
		r1, _, callErr := procInitAttrList.Call(uintptr(unsafe.Pointer(&attrBuf[0])), 1, 0, uintptr(unsafe.Pointer(&attrSize)))
		if r1 == 0 {
			syscall.CloseHandle(inR)
			syscall.CloseHandle(outW)
			t.Fatalf("InitializeProcThreadAttributeList: %v", callErr)
		}
		defer procDeleteAttrList.Call(uintptr(unsafe.Pointer(&attrBuf[0])))

		r1, _, callErr = procUpdateAttr.Call(
			uintptr(unsafe.Pointer(&attrBuf[0])),
			0,
			procThreadAttributePseudoConsole,
			hPC,
			unsafe.Sizeof(hPC),
			0,
			0,
		)
		if r1 == 0 {
			syscall.CloseHandle(inR)
			syscall.CloseHandle(outW)
			t.Fatalf("UpdateProcThreadAttribute: %v", callErr)
		}

		t.Setenv("CODER_TEST_CONSOLE_MODE", modeHex)

		var si startupInfoEx
		si.si.Cb = uint32(unsafe.Sizeof(si))
		si.si.Flags = startfUseStdHandles
		si.attributeList = unsafe.Pointer(&attrBuf[0])

		cmdLine := `"` + exe + `" -test.run=^TestREPLConsoleHelperProcess$`
		cmdPtr, err := syscall.UTF16PtrFromString(cmdLine)
		if err != nil {
			t.Fatalf("UTF16PtrFromString: %v", err)
		}

		var pi syscall.ProcessInformation
		err = syscall.CreateProcess(
			nil,
			cmdPtr,
			nil,
			nil,
			false,
			extendedStartupInfoPresent,
			nil,
			nil,
			&si.si,
			&pi,
		)
		syscall.CloseHandle(inR)
		syscall.CloseHandle(outW)
		if err != nil {
			t.Fatalf("CreateProcess: %v", err)
		}
		defer syscall.CloseHandle(pi.Process)
		defer syscall.CloseHandle(pi.Thread)

		var (
			outMu  sync.Mutex
			outBuf bytes.Buffer
		)
		getOut := func() string {
			outMu.Lock()
			defer outMu.Unlock()
			return outBuf.String()
		}
		promptSeen := make(chan struct{}, 1)
		readDone := make(chan struct{})
		go func() {
			defer close(readDone)
			buf := make([]byte, 4096)
			signaled := false
			for {
				var n uint32
				if err := syscall.ReadFile(outR, buf, &n, nil); err != nil || n == 0 {
					return
				}
				outMu.Lock()
				outBuf.Write(buf[:n])
				hasPrompt := !signaled && strings.Contains(outBuf.String(), "coder>")
				outMu.Unlock()
				if hasPrompt {
					signaled = true
					promptSeen <- struct{}{}
				}
			}
		}()

		select {
		case <-promptSeen:
		case <-time.After(5 * time.Second):
			_ = syscall.TerminateProcess(pi.Process, 1)
			t.Fatalf("timed out waiting for coder> prompt under mode %s; output: %q", modeHex, getOut())
		}

		// Type /help with a backspace typo correction, then /exit using CR (\r) as Enter.
		for _, ch := range []byte("/helx\x7fp\r/exit\r") {
			var written uint32
			if err := syscall.WriteFile(inW, []byte{ch}, &written, nil); err != nil {
				_ = syscall.TerminateProcess(pi.Process, 1)
				t.Fatalf("WriteFile: %v", err)
			}
			time.Sleep(15 * time.Millisecond)
		}

		waitRes, waitErr := syscall.WaitForSingleObject(pi.Process, 5000)
		if waitErr != nil || waitRes != syscall.WAIT_OBJECT_0 {
			_ = syscall.TerminateProcess(pi.Process, 1)
			t.Fatalf("REPL stuck under initial console mode %s (wait=%d, err=%v); output: %q", modeHex, waitRes, waitErr, getOut())
		}

		var exitCode uint32
		if err := syscall.GetExitCodeProcess(pi.Process, &exitCode); err != nil || exitCode != 0 {
			t.Fatalf("helper exited with code %d (err=%v) under mode %s; output: %q", exitCode, err, modeHex, getOut())
		}

		closePC()
		<-readDone

		got := getOut()
		if !strings.Contains(got, "List REPL commands") {
			t.Fatalf("expected /help output under mode %s, got: %q", modeHex, got)
		}
	}

	for _, modeHex := range []string{"0x0200", "0x0000", "0x0006", "0x01f1"} {
		t.Run("mode_"+modeHex, func(t *testing.T) {
			runConPTYCase(t, modeHex)
		})
	}
}
