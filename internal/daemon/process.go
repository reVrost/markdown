package daemon

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

func IsRunning(pid int) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	if err == nil {
		return true
	}
	if errors.Is(err, os.ErrProcessDone) {
		return false
	}
	var errno syscall.Errno
	if errors.As(err, &errno) && errno == syscall.ESRCH {
		return false
	}
	return true
}

func Stop(pid int, timeout time.Duration, force bool) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid %d", pid)
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return fmt.Errorf("find process %d: %w", pid, err)
	}

	if err := proc.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		var errno syscall.Errno
		if !(errors.As(err, &errno) && errno == syscall.ESRCH) {
			return fmt.Errorf("signal process %d: %w", pid, err)
		}
	}

	if waitForExit(pid, timeout) {
		return nil
	}
	if !force {
		return fmt.Errorf("process %d did not exit within %s", pid, timeout)
	}

	if err := proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		var errno syscall.Errno
		if !(errors.As(err, &errno) && errno == syscall.ESRCH) {
			return fmt.Errorf("force kill process %d: %w", pid, err)
		}
	}
	if waitForExit(pid, 1500*time.Millisecond) {
		return nil
	}
	return fmt.Errorf("process %d still running after force kill", pid)
}

func waitForExit(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !IsRunning(pid) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return !IsRunning(pid)
}
