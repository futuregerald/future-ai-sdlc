//go:build !windows

package syncbundle

import (
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"time"
)

func probePrismSocket(sockPath string) error {
	if _, err := os.Lstat(sockPath); err != nil {
		return nil
	}
	conn, err := net.DialTimeout("unix", sockPath, 250*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		return fmt.Errorf("prism daemon is running (active socket %s); stop Prism daemon before importing", sockPath)
	}
	return nil
}

func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	if err == nil || errors.Is(err, syscall.EPERM) {
		return true
	}
	return false
}
