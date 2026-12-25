// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/issue9/cache/drivers/memory"
	"github.com/issue9/mux/v10"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/server/registry"
	"github.com/issue9/web/startuptest"
)

var _ web.Startup = &gatewayStartup{}

func TestNewGateway(t *testing.T) {
	a := assert.New(t, false)
	c := memory.New() // 默认的缓存系统用的是内存类型的，保证引用同一个。

	reg := registry.NewCache(web.NewCache("reg:", c), registry.NewRandomStrategy(), time.Second)

	// s1
	s1, _ := newService(a, "s1", reg, c)
	go s1.Serve()
	defer s1.Close(0)
	s1.Routers().New("default", nil).Get("/mux/test", buildHandler(201))

	// s2
	s2, _ := newService(a, "s2", reg, c)
	go s2.Serve()
	defer s2.Close(0)
	s2.Routers().New("default", nil).Get("/mux/test", buildHandler(202))

	// 等待 s1 和 s2 初始化完成
	time.Sleep(500 * time.Millisecond)

	// Registry 和 Mapper 是空的
	g, err := NewGateway("app", nil, nil, newOptions(a, WithVersion("0.1.0"))...)
	a.Equal(err, locales.NewFieldError("Registry", locales.CanNotBeEmpty)).Nil(g)

	mapper := map[string]mux.Matcher{
		"s1": mux.NewPathVersion("", "/s1"),
		"s2": mux.NewPathVersion("", "/s2"),
	}
	sg := startuptest.NewServerStartup(a)
	g, err = NewGateway("app", reg, mapper, newOptions(a,
		WithVersion("0.1.0"),
		WithCache(c),
		WithStartup(sg),
	)...)
	a.NotError(err).NotNil(g)
	a.Equal(g.ID(), "app").Equal(g.Version(), "0.1.0")
	g.Routers().New("default", nil).Get("/mux/test", buildHandler(203))

	go g.Serve()
	defer g.Close(0)

	sg.Get("/s1/mux/test").Do().Status(201)
	sg.Get("/s2/mux/test").Do().Status(202)
	sg.Get("/s3/mux/test").Do().Status(http.StatusNotFound)
	sg.Get("/mux/test").Do().Status(203)
}
