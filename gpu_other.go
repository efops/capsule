//go:build !linux

package main

import (
	"errors"
	"os"
)

func gpuLock(f *os.File, alone bool) error {
	return errors.New("capsules run on Linux")
}
