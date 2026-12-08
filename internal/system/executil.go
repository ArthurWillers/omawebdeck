package system

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"syscall"
	"time"
)

const maxCapturedBytes = 64 * 1024

// CleanEnv returns a minimal explicit environment for child processes,
// avoiding leaking unrelated server/session environment variables.
func CleanEnv() []string {
	allow := []string{
		"PATH",
		"HOME",
		"USER",
		"XDG_RUNTIME_DIR",
		"DBUS_SESSION_BUS_ADDRESS",
		"WAYLAND_DISPLAY",
		"HYPRLAND_INSTANCE_SIGNATURE",
		"DISPLAY",
	}
	env := make([]string, 0, len(allow)+1)
	for _, k := range allow {
		if v, ok := os.LookupEnv(k); ok && v != "" {
			env = append(env, k+"="+v)
		}
	}
	env = append(env, "LC_ALL=C")
	return env
}

// LimitedBuffer caps written bytes to maxBytes so noisy subprocesses cannot exhaust memory.
type LimitedBuffer struct {
	buf      bytes.Buffer
	maxBytes int
}

func (l *LimitedBuffer) Write(p []byte) (int, error) {
	if l.maxBytes <= 0 {
		l.maxBytes = maxCapturedBytes
	}
	rem := l.maxBytes - l.buf.Len()
	if rem > 0 {
		if len(p) > rem {
			l.buf.Write(p[:rem])
		} else {
			l.buf.Write(p)
		}
	}
	return len(p), nil
}

func (l *LimitedBuffer) String() string {
	return l.buf.String()
}

// runCommandGroup runs a command in its own process group with clean env,
// closed stdin, capped output, and process-group kill on timeout.
func runCommandGroup(timeout time.Duration, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.Command(name, args...)
	cmd.Env = CleanEnv()
	cmd.Stdin = nil
	outBuf := &LimitedBuffer{maxBytes: maxCapturedBytes}
	cmd.Stdout = outBuf
	cmd.Stderr = outBuf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		return err
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		<-done
		return ctx.Err()
	}
}
