// Package coldmove encodes a password-protected CCBox migration stream.
// Callers must stage output privately until Open has authenticated the end.
package coldmove

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"

	"github.com/klauspost/compress/zstd"
	"golang.org/x/crypto/argon2"
)

const (
	magic      = "CCBOXVM\x01"
	block      = 1 << 20
	maxEncoded = 2 * block
)

var errInvalid = errors.New("迁移包损坏、格式不支持或密码错误")

// A fresh salt gives each archive its own key. The counter authenticates
// order. An authenticated empty frame commits the end of the stream.
type frames struct {
	ctx  context.Context
	aead cipher.AEAD
	seq  uint64
}

func newFrames(ctx context.Context, password, salt []byte) (*frames, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := argon2.IDKey(password, salt, 3, 64*1024, 2, 32)
	defer clear(key)
	c, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	a, err := cipher.NewGCM(c)
	if err != nil {
		return nil, err
	}
	return &frames{ctx: ctx, aead: a}, nil
}

func (f *frames) nonce() []byte {
	f.seq++
	b := make([]byte, 12)
	binary.BigEndian.PutUint64(b[4:], f.seq)
	return b
}

type encoder struct {
	*frames
	out io.Writer
	z   *zstd.Encoder
	buf []byte
}

func (e *encoder) frame(p []byte) error {
	if err := e.ctx.Err(); err != nil {
		return err
	}
	b := e.buf[:4]
	if len(p) > 0 {
		b = e.z.EncodeAll(p, b)
	}
	binary.BigEndian.PutUint32(b[:4], uint32(len(b)-4+e.aead.Overhead()))
	b = e.aead.Seal(b[:4], e.nonce(), b[4:], b[:4])
	e.buf = b
	n, err := e.out.Write(b)
	if err == nil && n != len(b) {
		return io.ErrShortWrite
	}
	return err
}
func (e *encoder) Write(p []byte) (int, error) {
	n := 0
	for len(p) > 0 {
		size := min(block, len(p))
		if err := e.frame(p[:size]); err != nil {
			return n, err
		}
		n += size
		p = p[size:]
	}
	return n, nil
}

func Seal(ctx context.Context, dst io.Writer, password []byte, write func(io.Writer) error) error {
	if len(password) < 12 {
		return errors.New("迁移密码至少需要 12 字节")
	}
	salt := make([]byte, 32)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	f, err := newFrames(ctx, password, salt)
	if err != nil {
		return err
	}
	z, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithEncoderLevel(zstd.SpeedFastest))
	if err != nil {
		return err
	}
	defer z.Close()
	if _, err = dst.Write(append([]byte(magic), salt...)); err != nil {
		return err
	}
	e := &encoder{frames: f, out: dst, z: z, buf: make([]byte, 4, maxEncoded+4)}
	w := bufio.NewWriterSize(e, block)
	if err = write(w); err != nil {
		return err
	}
	if err = w.Flush(); err != nil {
		return err
	}
	return e.frame(nil)
}

type decoder struct {
	*frames
	src                   io.Reader
	z                     *zstd.Decoder
	buf, plain, remaining []byte
	done                  bool
}

func (d *decoder) Read(p []byte) (int, error) {
	if err := d.ctx.Err(); err != nil {
		return 0, err
	}
	if d.done {
		return 0, io.EOF
	}
	if len(d.remaining) == 0 {
		header := d.buf[:4]
		if _, err := io.ReadFull(d.src, header); err != nil {
			return 0, errInvalid
		}
		size := binary.BigEndian.Uint32(header)
		if size > maxEncoded || size < uint32(d.aead.Overhead()) {
			return 0, errInvalid
		}
		b := d.buf[4 : 4+size]
		if _, err := io.ReadFull(d.src, b); err != nil {
			return 0, errInvalid
		}
		data, err := d.aead.Open(b[:0], d.nonce(), b, header)
		if err != nil {
			return 0, errInvalid
		}
		if len(data) == 0 {
			if _, err = io.ReadFull(d.src, header[:1]); err != io.EOF {
				return 0, errInvalid
			}
			d.done = true
			return 0, io.EOF
		}
		d.remaining, err = d.z.DecodeAll(data, d.plain[:0])
		if err != nil || len(d.remaining) == 0 || len(d.remaining) > block {
			return 0, errInvalid
		}
	}
	n := copy(p, d.remaining)
	d.remaining = d.remaining[n:]
	return n, nil
}

func Open(ctx context.Context, src io.Reader, password []byte, read func(io.Reader) error) error {
	var header [len(magic) + 32]byte
	if _, err := io.ReadFull(src, header[:]); err != nil || !bytes.Equal(header[:len(magic)], []byte(magic)) {
		return errInvalid
	}
	f, err := newFrames(ctx, password, header[len(magic):])
	if err != nil {
		return err
	}
	z, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(8<<20), zstd.WithDecodeAllCapLimit(true))
	if err != nil {
		return err
	}
	defer z.Close()
	d := &decoder{frames: f, src: src, z: z, buf: make([]byte, maxEncoded+4), plain: make([]byte, block)}
	if err = read(d); err != nil {
		return err
	}
	if _, err = d.Read(header[:1]); err != io.EOF {
		return errInvalid
	}
	return nil
}
