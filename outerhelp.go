package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// capsule's own cipher has a second implementation, in Rust (cipher/), which
// is about twice as fast. It is a program of its own, capsule-cipher, and
// capsule hands the work to it when it lies beside the capsule binary;
// without it everything is done here, in Go, and gives the same bytes.
//
// CAPSULE_CIPHER=off keeps to Go. CAPSULE_CIPHER=require refuses to go on
// without the program, for whoever wants to be sure which one ran.
const cipherProgram = "capsule-cipher"

var (
	cipherHelperOnce sync.Once
	cipherHelperPath string
	cipherHelperWhy  error // why there is none, for "require"
)

// cipherHelper returns the program to hand the cipher to, or "" for none.
func cipherHelper() (string, error) {
	mode := os.Getenv("CAPSULE_CIPHER")
	switch mode {
	case "off":
		return "", nil
	case "", "require":
	default:
		return "", fmt.Errorf("CAPSULE_CIPHER is %q: it is off, require, or not set", mode)
	}
	cipherHelperOnce.Do(func() { cipherHelperPath, cipherHelperWhy = findCipherHelper() })
	if cipherHelperPath == "" && mode == "require" {
		return "", fmt.Errorf("CAPSULE_CIPHER=require, and %s cannot be used: %w", cipherProgram, cipherHelperWhy)
	}
	return cipherHelperPath, nil
}

// findCipherHelper looks beside this binary and nowhere else: not in PATH,
// not where an environment variable points. The program is given keys, so
// it must be as hard to replace as capsule itself: a regular file that only
// its owner can write, owned by root or by whoever owns the capsule binary.
// Before it is trusted with anything it has to pass its own check against
// the specification's test vectors.
func findCipherHelper() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(self), cipherProgram)
	info, err := os.Lstat(path)
	if err != nil {
		return "", errors.New("it is not beside the capsule binary")
	}
	own, err := os.Stat(self)
	if err != nil {
		return "", err
	}
	owner, mine := info.Sys().(*syscall.Stat_t).Uid, own.Sys().(*syscall.Stat_t).Uid
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o022 != 0 || (owner != 0 && owner != mine) {
		return "", fmt.Errorf("%s must be a regular file that only its owner can write, owned by root or by the owner of the capsule binary", path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, path, "selftest").CombinedOutput(); err != nil {
		return "", fmt.Errorf("%s does not pass its own check: %s", path, strings.TrimSpace(string(out)))
	}
	return path, nil
}

// cipherHelperHead is what the program reads first: no secret is ever an argument.
func cipherHelperHead(key, nonce []byte, mark string) []byte {
	head := append(append(append([]byte{}, key...), nonce...), byte(len(mark)))
	return append(head, mark...)
}

// outerLayerWriter lays the cipher over what is written to it; Close writes the tag.
type outerLayerWriter interface {
	io.Writer
	Close() error
	abort() // gives up; does nothing after Close
}

// outerLayerReader takes it off. finish, once everything has been read,
// says whether the tag matched; abort gives up before that.
type outerLayerReader interface {
	io.Reader
	finish() error
	abort()
}

func (o *outer2Reader) abort() {}
func (o *outer2Writer) abort() {}

// newOuterLayerWriter writes the nonce to w and returns what lays the
// cipher over the rest: the program if there is one, this code if not.
func newOuterLayerWriter(w io.Writer, key, nonce []byte, mark string) (outerLayerWriter, error) {
	path, err := cipherHelper()
	if err != nil {
		return nil, err
	}
	if path == "" {
		own, err := newOuter2Writer(w, key, nonce, mark)
		if err != nil {
			return nil, err
		}
		return own, nil
	}
	if _, err := w.Write(nonce); err != nil {
		return nil, err
	}
	h := &helperWriter{cmd: exec.Command(path, "seal")}
	h.cmd.Stdout, h.cmd.Stderr = w, &h.said
	in, err := h.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := h.cmd.Start(); err != nil {
		return nil, err
	}
	h.pipe, h.in = in, bufio.NewWriterSize(in, 256<<10)
	if _, err := h.in.Write(cipherHelperHead(key, nonce, mark)); err != nil {
		h.cmd.Process.Kill()
		h.cmd.Wait()
		return nil, err
	}
	return h, nil
}

type helperWriter struct {
	cmd  *exec.Cmd
	pipe io.WriteCloser
	in   *bufio.Writer
	said bytes.Buffer
	over bool
}

func (h *helperWriter) abort() {
	if h.over {
		return
	}
	h.over = true
	h.cmd.Process.Kill()
	h.pipe.Close()
	h.cmd.Wait()
}

func (h *helperWriter) Write(p []byte) (int, error) { return h.in.Write(p) }

func (h *helperWriter) Close() error {
	h.over = true
	err := h.in.Flush()
	if cerr := h.pipe.Close(); err == nil {
		err = cerr
	}
	if werr := h.cmd.Wait(); werr != nil {
		return fmt.Errorf("%s: %s", cipherProgram, strings.TrimSpace(h.said.String()+" "+werr.Error()))
	}
	return err
}

// newOuterLayerReader reads the nonce from r and returns what takes the cipher off the rest.
func newOuterLayerReader(r io.Reader, key []byte, mark string) (outerLayerReader, error) {
	path, err := cipherHelper()
	if err != nil {
		return nil, err
	}
	if path == "" {
		own, err := newOuter2Reader(r, key, mark)
		if err != nil {
			return nil, err
		}
		return own, nil
	}
	nonce := make([]byte, outer2Nonce)
	if _, err := io.ReadFull(r, nonce); err != nil {
		return nil, errors.New("encrypted rootfs is cut short")
	}
	h := &helperReader{cmd: exec.Command(path, "open")}
	h.cmd.Stdin, h.cmd.Stderr = io.MultiReader(bytes.NewReader(cipherHelperHead(key, nonce, mark)), r), &h.said
	if h.out, err = h.cmd.StdoutPipe(); err != nil {
		return nil, err
	}
	if err := h.cmd.Start(); err != nil {
		return nil, err
	}
	return h, nil
}

type helperReader struct {
	cmd  *exec.Cmd
	out  io.ReadCloser
	said bytes.Buffer
	over bool
}

func (h *helperReader) Read(p []byte) (int, error) { return h.out.Read(p) }

func (h *helperReader) finish() error {
	var one [1]byte
	n, _ := io.ReadFull(h.out, one[:])
	if n != 0 {
		h.abort()
		return errors.New("encrypted rootfs has more in it than it should")
	}
	h.over = true
	err := h.cmd.Wait()
	var status *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &status) && status.ExitCode() == 3:
		return errors.New("encrypted rootfs was changed: the tag of capsule's own cipher does not match")
	}
	return fmt.Errorf("%s: %s", cipherProgram, strings.TrimSpace(h.said.String()+" "+err.Error()))
}

func (h *helperReader) abort() {
	if h.over {
		return
	}
	h.over = true
	h.cmd.Process.Kill()
	io.Copy(io.Discard, h.out)
	h.cmd.Wait()
}
