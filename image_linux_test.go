package main

import (
	"os"
	"path/filepath"
	"testing"
)

// An image encrypted as a whole must never be taken for a plain ext4 image,
// nor the other way round: the first would be mounted as garbage, the second
// handed to dm-crypt and lost.
func TestEncryptedWholeIsToldApart(t *testing.T) {
	dir := t.TempDir()
	whole, plain, short := filepath.Join(dir, "whole.img"), filepath.Join(dir, "plain.img"), filepath.Join(dir, "short.img")
	os.WriteFile(whole, append([]byte(wholeImageMagic), make([]byte, 8192)...), 0o600)
	os.WriteFile(plain, make([]byte, 8192), 0o600) // an ext4 image begins with zeros
	os.WriteFile(short, []byte("capsule"), 0o600)
	if !encryptedWhole(whole) {
		t.Error("an image with the header was not recognised")
	}
	for _, image := range []string{plain, short, filepath.Join(dir, "missing.img")} {
		if encryptedWhole(image) {
			t.Errorf("%s was taken for an image encrypted as a whole", filepath.Base(image))
		}
	}
	if len(wholeImageMagic) > wholeImageOffset {
		t.Error("the header does not fit in the room left for it")
	}
	if a, b := wholeName(whole), wholeName(plain); a == b || len(a) > 60 {
		t.Errorf("device names must differ per image and stay short: %s %s", a, b)
	}
}
