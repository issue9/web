// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import (
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/issue9/cache"
)

func TestNewHTTP(t *testing.T) {
	a := assert.New(t, false)

	srv, err := NewHTTP("app", WithVersion("0.1.0"))
	a.NotError(err).NotNil(srv).
		False(srv.Uptime().IsZero()).
		NotNil(srv.Cache()).
		Equal(srv.Location(), time.Local)

	d, ok := srv.Cache().(cache.Driver)
	a.True(ok).
		NotNil(d).
		True(srv.Negotiation().CanCompress())
	srv.Negotiation().SetCompress(false)
	a.False(srv.Negotiation().CanCompress())
}
