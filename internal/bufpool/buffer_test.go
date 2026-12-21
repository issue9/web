// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package bufpool

import (
	"testing"

	"github.com/issue9/assert/v6"
)

func TestBuffer(t *testing.T) {
	a := assert.New(t, false)
	b := New()
	a.Empty(b.Bytes()).Empty(b.String())

	b.AppendString("hello")
	b.AppendBytes(',', ' ', 'w', 'o', 'r', 'l', 'd')
	want := []byte("hello, world")
	a.Equal(b.Bytes(), want).Equal(b.String(), string(want))

	b.Reset()
	a.Empty(b.Bytes()).Empty(b.String())

	b.Free()
}

func TestNewResetsFreedBuffer(t *testing.T) {
	a := assert.New(t, false)
	b := New()
	b.AppendString("old contents")
	b.Free()

	b = New()
	a.Empty(b.Bytes())
	b.Free()
}
