// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package sse

import "testing"

func BenchmarkSource_bytes(b *testing.B) {
	s := &Source{retry: "50"}
	for b.Loop() {
		b := s.bytes([]string{"111", "222"}, "event", "1")
		b.Free()
	}
}
