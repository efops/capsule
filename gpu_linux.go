//go:build linux

package main

import (
	"errors"
	"os"
	"syscall"
)

// gpuLock marks a GPU's device file as in use by a capsule: for that capsule
// alone, or together with others. It does not wait: errGPUHeld says another
// capsule's mark stands in the way.
func gpuLock(f *os.File, alone bool) error {
	how := syscall.LOCK_SH
	if alone {
		how = syscall.LOCK_EX
	}
	for {
		err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EWOULDBLOCK):
			return errGPUHeld
		}
		return err
	}
}
