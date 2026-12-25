// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import (
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/issue9/cache/drivers/memory"

	"github.com/issue9/web"
	"github.com/issue9/web/server/registry"
)

var _ web.Startup = &serviceStartup{}

func TestNewService(t *testing.T) {
	a := assert.New(t, false)

	// Registry 和 Peer 是空的
	srv, err := NewService("app", nil, nil, newOptions(a)...)
	a.Error(err).Nil(srv)

	c := memory.New()
	reg := registry.NewCache(web.NewCache("reg:", c), registry.NewRandomStrategy(), time.Second)

	srv, startup := newService(a, "app", reg, c)
	a.Equal(srv.ID(), "app").Equal(srv.Version(), "0.1.0")

	srv.Routers().New("default", nil).Get("/mux/test", buildHandler(202))

	go srv.Serve()
	defer srv.Close(0)

	startup.Get("/mux/test").Do().Status(202)
}
