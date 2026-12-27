//go:build unix

package main

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

const asCommand = "LINES_TEST_AS_COMMAND"

func TestMain(m *testing.M) {
	if os.Getenv(asCommand) != "" {
		main()
	}
	os.Exit(m.Run())
}

func TestSecondSignalStopsTheCommandWhileItsWarningsWait(t *testing.T) {
	for name, s := range map[string]syscall.Signal{"interrupt": syscall.SIGINT, "terminate": syscall.SIGTERM} {
		t.Run(name, func(t *testing.T) {
			program, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			command := exec.CommandContext(t.Context(), program)
			command.Env = append(os.Environ(), asCommand+"=1")
			command.Stdin = strings.NewReader(strings.Repeat("%%{init: {\"theme\": \"x\"}}%%\n", 1500) + source)
			unread, waiting, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer unread.Close()
			command.Stderr = waiting
			if err := command.Start(); err != nil {
				t.Fatal(err)
			}
			waiting.Close()
			if _, err := unread.Read(make([]byte, 1)); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- command.Wait() }()
			again, late := time.NewTicker(50*time.Millisecond), time.After(5*time.Second)
			defer again.Stop()
			for {
				select {
				case <-done:
					return
				case <-again.C:
					_ = command.Process.Signal(s)
				case <-late:
					_ = command.Process.Kill()
					<-done
					t.Fatal("the command still waits after many signals")
				}
			}
		})
	}
}
