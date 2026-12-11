//go:build !windows

package repl

import "io"

type consoleState struct{}

func prepareConsole(_ io.Reader, _, _ io.Writer, _ bool) *consoleState {
	return &consoleState{}
}

func (*consoleState) EnsureInputMode() {}

func (*consoleState) Restore() {}
