// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package bufpool

import (
	"testing"

	"github.com/issue9/assert/v6"
)

type appender struct{}

func (a appender) AppendText(bs []byte) ([]byte, error) {
	return append(bs, "appender"...), nil
}

func TestBuffer(t *testing.T) {
	a := assert.New(t, false)
	b := New()
	a.Empty(b.Bytes()).Empty(b.String())

	b.AppendString("hello")
	b.AppendBytes(',', ' ', 'w', 'o', 'r', 'l', 'd')
	want := []byte("hello, world")
	a.Equal(b.Bytes(), want).StrictEqual(b.String(), string(want))

	b.Reset()
	a.Empty(b.Bytes()).Empty(b.String())

	a.NotError(b.AppendTextAppender(appender{}))
	a.StrictEqual(b.String(), "appender")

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
