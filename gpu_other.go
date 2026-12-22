//go:build !linux

package main

import (
	"errors"
	"os"
)

func gpuLock(f *os.File, alone bool) error {
	return errors.New("capsules run on Linux")
}

func (h *gpuHost) limitMemory(g *Gpus, cg string, rooms *map[int]gpuRoom) (func(), error) {
	return nil, errors.New("capsules run on Linux")
}

func setGPUMemory(cg string, given []gpuDevice, rooms map[int]gpuRoom, limit int64) error {
	return errors.New("capsules run on Linux")
}
