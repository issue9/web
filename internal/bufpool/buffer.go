// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

// Package bufpool 池化的 []byte 管理
package bufpool

import (
	"encoding"
	"sync"
)

var bufferPool = &sync.Pool{New: func() any {
	return &Buffer{b: make([]byte, 0, 1<<8)}
}}

type Buffer struct {
	b []byte
}

func New() *Buffer {
	b := bufferPool.Get().(*Buffer)
	b.Reset()
	return b
}

func (b *Buffer) Free() { bufferPool.Put(b) }

func (b *Buffer) Reset() { b.b = b.b[:0] }

func (b *Buffer) Bytes() []byte { return b.b }

func (b *Buffer) String() string { return string(b.b) }

func (b *Buffer) AppendBytes(bs ...byte) { b.b = append(b.b, bs...) }

func (b *Buffer) AppendString(s string) { b.b = append(b.b, s...) }

func (b *Buffer) AppendTextAppender(ta encoding.TextAppender) (err error) {
	b.b, err = ta.AppendText(b.b)
	return err
}
