package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"
)

// readSecret reads one line without showing it when in is a terminal. Piped input is read as it is.
func readSecret(in io.Reader, prompt io.Writer) (string, error) {
	f, ok := in.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		line, _ := bufio.NewReader(in).ReadString('\n')
		return line, nil
	}
	fd := int(f.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return "", err
	}
	// Ctrl+C while typing must not leave the terminal with echo switched off.
	signals := make(chan os.Signal, 1)
	done := make(chan struct{})
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer func() {
		signal.Stop(signals)
		close(done)
	}()
	go func() {
		select {
		case s := <-signals:
			_ = term.Restore(fd, state)
			fmt.Fprintln(prompt)
			// End the way the signal would have ended us; Windows can't send it, so exit.
			signal.Reset(s)
			if p, err := os.FindProcess(os.Getpid()); err == nil && p.Signal(s) == nil {
				return
			}
			os.Exit(130)
		case <-done:
		}
	}()
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(prompt) // the Enter was not echoed either
	if err != nil && err != io.EOF {
		return "", err
	}
	return string(b), nil
}
