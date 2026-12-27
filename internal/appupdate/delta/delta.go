// Package delta rebuilds one byte-exact Windows setup file. The format has
// no filenames, executable instructions, decompressor, or guest inputs.
package delta

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
)

const (
	Magic    = "CCBOXD1\n"
	MaxSize  = 512 << 20
	minBlock = 16 << 10
	maxBlock = 128 << 10
	literal  = ^uint32(0)
)

var ErrInvalid = errors.New("更新差分与安装包不匹配")

type header struct {
	Magic         [8]byte
	Base, Target  uint32
	Before, After [32]byte
}

type block struct{ Offset, Length uint32 }

// A content-defined boundary re-synchronizes after additions in the NSIS
// stream. Only SHA-256 matches permit block reuse.
var gear = func() (g [256]uint32) {
	for i := range g {
		sum := sha256.Sum256([]byte{byte(i)})
		g[i] = binary.LittleEndian.Uint32(sum[:])
	}
	return
}()

func blocks(src io.Reader, visit func(uint32, []byte) error) error {
	b := bufio.NewReaderSize(src, maxBlock)
	var offset uint32
	for {
		data, err := b.Peek(maxBlock)
		if err != nil && err != io.EOF {
			return err
		}
		if len(data) == 0 {
			return nil
		}
		var rolling uint32
		end := len(data)
		for i := minBlock - 1; i < len(data); i++ {
			rolling = (rolling << 1) + gear[data[i]]
			if rolling&0x7fff == 0 {
				end = i + 1
				break
			}
		}
		if err := visit(offset, data[:end]); err != nil {
			return err
		}
		if _, err := b.Discard(end); err != nil {
			return err
		}
		offset += uint32(end)
	}
}

func describe(ctx context.Context, r io.ReadSeeker) (uint32, [32]byte, error) {
	var sum [32]byte
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return 0, sum, err
	}
	if err := ctx.Err(); err != nil {
		return 0, sum, err
	}
	h := sha256.New()
	var size uint32
	buf := make([]byte, maxBlock)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			size += uint32(n)
			h.Write(buf[:n])
		}
		if size > MaxSize {
			return 0, sum, ErrInvalid
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, sum, err
		}
		if ctx.Err() != nil {
			return 0, sum, ctx.Err()
		}
		if n == 0 {
			return 0, sum, io.ErrNoProgress
		}
	}
	if size == 0 {
		return 0, sum, ErrInvalid
	}
	copy(sum[:], h.Sum(nil))
	_, err := r.Seek(0, io.SeekStart)
	return size, sum, err
}

func Build(base, target io.ReadSeeker, out io.Writer) error {
	var h header
	copy(h.Magic[:], Magic)
	var err error
	h.Base, h.Before, err = describe(context.Background(), base)
	if err != nil {
		return err
	}
	h.Target, h.After, err = describe(context.Background(), target)
	if err != nil {
		return err
	}
	index := map[[32]byte]uint32{}
	if err = blocks(io.LimitReader(base, int64(h.Base)), func(offset uint32, data []byte) error {
		index[sha256.Sum256(data)] = offset
		return nil
	}); err != nil {
		return err
	}
	if err = binary.Write(out, binary.BigEndian, h); err != nil {
		return err
	}
	return blocks(io.LimitReader(target, int64(h.Target)), func(_ uint32, data []byte) error {
		offset, ok := index[sha256.Sum256(data)]
		if !ok {
			offset = literal
		}
		if err := binary.Write(out, binary.BigEndian, block{offset, uint32(len(data))}); err != nil {
			return err
		}
		if !ok {
			n, err := out.Write(data)
			if err != nil {
				return err
			}
			if n != len(data) {
				return io.ErrShortWrite
			}
		}
		return nil
	})
}

// Apply writes to an unpublished temporary file. The caller supplies the
// full installer's size and digest independently of the patch header.
func Apply(ctx context.Context, base io.ReadSeeker, patch io.Reader, out io.Writer, size int64, want [32]byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var h header
	if binary.Read(patch, binary.BigEndian, &h) != nil || string(h.Magic[:]) != Magic || size <= 0 || size > MaxSize || int64(h.Target) != size || h.After != want {
		return ErrInvalid
	}
	n, digest, err := describe(ctx, base)
	if err != nil {
		return err
	}
	if n != h.Base || digest != h.Before {
		return ErrInvalid
	}
	buf := make([]byte, maxBlock)
	hash := sha256.New()
	dst := io.MultiWriter(out, hash)
	for left := h.Target; left > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		var b block
		if binary.Read(patch, binary.BigEndian, &b) != nil || b.Length == 0 || b.Length > maxBlock || b.Length > left || b.Length < minBlock && b.Length != left {
			return ErrInvalid
		}
		src := patch
		if b.Offset != literal {
			if b.Offset >= n || b.Length > n-b.Offset {
				return ErrInvalid
			}
			if _, err := base.Seek(int64(b.Offset), io.SeekStart); err != nil {
				return err
			}
			src = base
		}
		data := buf[:b.Length]
		if _, err := io.ReadFull(src, data); err != nil {
			return ErrInvalid
		}
		if _, err := dst.Write(data); err != nil {
			return err
		}
		left -= b.Length
	}
	if count, err := patch.Read(buf[:1]); count != 0 || err != io.EOF || [32]byte(hash.Sum(nil)) != want {
		return ErrInvalid
	}
	return ctx.Err()
}
