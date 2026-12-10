//go:build !windows

// Package resume redraws a Bubble Tea program after SIGSTOP and SIGCONT sent from outside.
package resume

import (
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/sys/unix"
)

// Watch takes the terminal back and clears the screen when p is continued after something
// else stopped it and the shell reset the terminal. Continued in the background, it leaves
// the terminal alone. The returned function stops watching.
func Watch(p *tea.Program) func() {
	ch := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(ch, syscall.SIGCONT)

	go func() {
		for {
			select {
			case <-done:
				return
			case <-ch:
			}

			front, err := unix.IoctlGetInt(int(os.Stdin.Fd()), unix.TIOCGPGRP)
			if err != nil || front != unix.Getpgrp() {
				continue
			}

			if p.ReleaseTerminal() == nil && p.RestoreTerminal() == nil {
				p.Send(tea.ClearScreen())
			}
		}
	}()

	return func() {
		signal.Stop(ch)
		close(done)
	}
}
