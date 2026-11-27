// Package proto is the binary wire format shared by the Go server and the
// browser client. One WebSocket binary message = one packet: a 1-byte message
// type followed by the fields below. All integers are little-endian (matches
// DataView's littleEndian=true on the JS side); floats are IEEE-754 float32.
package proto

import (
	"encoding/binary"
	"errors"
	"math"
	"unicode/utf8"
)

var (
	ErrTruncated   = errors.New("proto: truncated packet")
	ErrTrailing    = errors.New("proto: trailing bytes after message")
	ErrUnknownType = errors.New("proto: unknown message type")
	ErrBadString   = errors.New("proto: string too long or not valid UTF-8")
	ErrBadFloat    = errors.New("proto: non-finite float")
	ErrBadValue    = errors.New("proto: field value out of range")
	ErrBadCount    = errors.New("proto: element count out of range")
)

type writer struct{ b []byte }

func (w *writer) u8(v uint8)   { w.b = append(w.b, v) }
func (w *writer) i8(v int8)    { w.b = append(w.b, byte(v)) }
func (w *writer) u16(v uint16) { w.b = binary.LittleEndian.AppendUint16(w.b, v) }
func (w *writer) u32(v uint32) { w.b = binary.LittleEndian.AppendUint32(w.b, v) }
func (w *writer) f32(v float32) {
	w.b = binary.LittleEndian.AppendUint32(w.b, math.Float32bits(v))
}
func (w *writer) bool(v bool) {
	if v {
		w.u8(1)
	} else {
		w.u8(0)
	}
}

// str writes a u8 byte-length followed by UTF-8 bytes, truncating (on a rune
// boundary) if the caller passed something longer than max.
func (w *writer) str(s string, max int) {
	for len(s) > max {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	w.u8(uint8(len(s)))
	w.b = append(w.b, s...)
}

// reader never panics: the first failure sets err, after which every read
// returns a zero value. Callers check err once at the end.
type reader struct {
	b   []byte
	err error
}

func (r *reader) fail(e error) {
	if r.err == nil {
		r.err = e
	}
	r.b = nil
}

func (r *reader) take(n int) []byte {
	if r.err != nil || len(r.b) < n {
		r.fail(ErrTruncated)
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *reader) u8() uint8 {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}
func (r *reader) i8() int8 { return int8(r.u8()) }
func (r *reader) u16() uint16 {
	if b := r.take(2); b != nil {
		return binary.LittleEndian.Uint16(b)
	}
	return 0
}
func (r *reader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}
func (r *reader) f32() float32 {
	v := math.Float32frombits(r.u32())
	if f := float64(v); math.IsNaN(f) || math.IsInf(f, 0) {
		r.fail(ErrBadFloat)
		return 0
	}
	return v
}

// bool accepts only 0 or 1 so every valid packet has exactly one encoding.
func (r *reader) bool() bool {
	switch r.u8() {
	case 0:
		return false
	case 1:
		return true
	}
	r.fail(ErrBadValue)
	return false
}

func (r *reader) str(max int) string {
	n := int(r.u8())
	if n > max {
		r.fail(ErrBadString)
		return ""
	}
	b := r.take(n)
	if b == nil && n != 0 {
		return ""
	}
	if !utf8.Valid(b) {
		r.fail(ErrBadString)
		return ""
	}
	return string(b)
}
