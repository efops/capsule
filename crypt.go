package main

import (
	"archive/tar"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// The encrypted rootfs is a tar stream cut into AES-256-GCM chunks. Each
// chunk's header (length, plus a flag on the last one) is authenticated, so
// chunks cannot be reordered, dropped or cut short.
const (
	encMagic = "CAPSULE-ENC-1\n"
	// The same stream with capsule's own cipher laid over it (outer.go).
	// Version 1 of it is still opened, and no longer written.
	encMagicOuter = "CAPSULE-ENC-2\n"
	// Version 2: after the mark a nonce, at the end a tag (outer2.go).
	encMagicOuter2 = "CAPSULE-ENC-3\n"
	chunkSize      = 64 << 10
	lastChunk      = 1 << 31
)

type chunkWriter struct {
	aead cipher.AEAD
	w    io.Writer
	buf  []byte
	n    uint64
}

func (c *chunkWriter) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		room := chunkSize - len(c.buf)
		if room == 0 {
			if err := c.flush(false); err != nil {
				return 0, err
			}
			continue
		}
		take := min(room, len(p))
		c.buf = append(c.buf, p[:take]...)
		p = p[take:]
	}
	return total, nil
}

func (c *chunkWriter) flush(last bool) error {
	header := uint32(len(c.buf) + c.aead.Overhead())
	if last {
		header |= lastChunk
	}
	var head [4]byte
	binary.BigEndian.PutUint32(head[:], header)
	nonce := make([]byte, c.aead.NonceSize())
	binary.BigEndian.PutUint64(nonce[4:], c.n)
	c.n++
	if _, err := c.w.Write(head[:]); err != nil {
		return err
	}
	_, err := c.w.Write(c.aead.Seal(nil, nonce, c.buf, head[:]))
	c.buf = c.buf[:0]
	return err
}

type chunkReader struct {
	aead cipher.AEAD
	r    io.Reader
	buf  []byte
	n    uint64
	done bool
}

func (c *chunkReader) Read(p []byte) (int, error) {
	for len(c.buf) == 0 {
		if c.done {
			return 0, io.EOF
		}
		var head [4]byte
		if _, err := io.ReadFull(c.r, head[:]); err != nil {
			return 0, errors.New("encrypted rootfs is cut short")
		}
		header := binary.BigEndian.Uint32(head[:])
		size := header &^ lastChunk
		if size > chunkSize+uint32(c.aead.Overhead()) {
			return 0, errors.New("encrypted rootfs is corrupt")
		}
		sealed := make([]byte, size)
		if _, err := io.ReadFull(c.r, sealed); err != nil {
			return 0, errors.New("encrypted rootfs is cut short")
		}
		nonce := make([]byte, c.aead.NonceSize())
		binary.BigEndian.PutUint64(nonce[4:], c.n)
		c.n++
		plain, err := c.aead.Open(nil, nonce, sealed, head[:])
		if err != nil {
			return 0, errors.New("encrypted rootfs does not decrypt with this host's key")
		}
		c.buf, c.done = plain, header&lastChunk != 0
	}
	n := copy(p, c.buf)
	c.buf = c.buf[n:]
	return n, nil
}

// encryptTree writes root as an encrypted archive.
func encryptTree(root string, out io.Writer, key []byte) error {
	return encryptTreeUnder(root, out, key, false)
}

// encryptTreeUnder writes root as an encrypted archive, and with outer, lays
// capsule's own cipher over the result under a key of its own. With outer the
// key may be of any length; 64 bytes give the outer cipher all its key takes.
func encryptTreeUnder(root string, out io.Writer, key []byte, outer bool) error {
	magic := encMagic
	var layer outerLayerWriter
	if outer {
		var outerKey []byte
		key, outerKey = outer2Keys(key)
		if _, err := io.WriteString(out, encMagicOuter2); err != nil {
			return err
		}
		nonce := make([]byte, outer2Nonce)
		if _, err := rand.Read(nonce); err != nil {
			return err
		}
		var err error
		if layer, err = newOuterLayerWriter(out, outerKey, nonce, encMagicOuter2); err != nil {
			return err
		}
		defer layer.abort()    // does nothing once it has been closed
		out, magic = layer, "" // the mark is already written, in the clear
	}
	aead, err := newGCM(key)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(out, magic); err != nil {
		return err
	}
	cw := &chunkWriter{aead: aead, w: out}
	tw := tar.NewWriter(cw)
	if err := packTree(tw, root, ""); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := cw.flush(true); err != nil {
		return err
	}
	if layer != nil {
		return layer.Close()
	}
	return nil
}

// archiveMark reads the mark an encrypted archive begins with.
func archiveMark(path string) string {
	mark := make([]byte, len(encMagic))
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if _, err := io.ReadFull(f, mark); err != nil {
		return ""
	}
	return string(mark)
}

// underOwnCipher says whether a mark is one of an archive with capsule's own cipher over it.
func underOwnCipher(mark string) bool {
	return mark == encMagicOuter || mark == encMagicOuter2
}

// decryptTree unpacks an encrypted archive into dst, which must not exist.
// The caller still checks the result against the sealed hash.
func decryptTree(in io.Reader, key []byte, dst string) error {
	magic := make([]byte, len(encMagic))
	if _, err := io.ReadFull(in, magic); err != nil {
		return errors.New("rootfs.enc is not an encrypted rootfs")
	}
	// The outer cipher comes off first. What is under it is the stream as
	// it always was, under its own key, and is checked as always.
	var layer outerLayerReader
	switch string(magic) {
	case encMagic:
	case encMagicOuter:
		var outerKey []byte
		key, outerKey = outerKeys(key)
		in = &outerReader{s: outerStream{c: newOuterCipher(outerKey)}, r: in}
	case encMagicOuter2:
		var outerKey []byte
		key, outerKey = outer2Keys(key)
		var err error
		if layer, err = newOuterLayerReader(in, outerKey, encMagicOuter2); err != nil {
			return err
		}
		defer layer.abort() // does nothing once finish has been called
		in = layer
	default:
		return errors.New("rootfs.enc is not an encrypted rootfs")
	}
	aead, err := newGCM(key)
	if err != nil {
		return err
	}
	chunks := &chunkReader{aead: aead, r: in}
	if _, err = unpackTar(tar.NewReader(chunks), dst, true); err != nil {
		return err
	}
	if layer != nil {
		// To the last chunk, and then to the tag behind it.
		if _, err := io.Copy(io.Discard, chunks); err != nil {
			return err
		}
		return layer.finish()
	}
	return nil
}
