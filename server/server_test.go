// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/issue9/cache"
	"github.com/issue9/cache/drivers/memory"
	"github.com/issue9/logs/v8"
	"github.com/issue9/logs/v8/handlers"
	"github.com/issue9/mux/v10"
	"github.com/issue9/mux/v10/header"
	"golang.org/x/text/language"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/negotiation/codecs"
	"github.com/issue9/web/selector"
	"github.com/issue9/web/server/registry"
	"github.com/issue9/web/startuptest"
)

var (
	_ web.Startup = &gatewayStartup{}
	_ web.Startup = &serviceStartup{}
)

func buildHandler(code int) web.HandlerFunc {
	return func(ctx *web.Context) web.Responser {
		return web.ResponserFunc(func(ctx *web.Context) { ctx.Render(code, code) })
	}
}

func TestNewHTTP(t *testing.T) {
	a := assert.New(t, false)

	srv, err := NewHTTP("app", "0.1.0", nil)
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

func newOptions(a *assert.Assertion, o *Options) *Options {
	if o == nil {
		nego := web.NewNegotiation(language.English, nil)
		o = &Options{Startup: startuptest.NewHTTPServerStartup(a, false), Negotiation: nego} // 指定不存在的语言
	}

	if o.Logs == nil { // 默认重定向到 os.Stderr
		o.Logs = logs.New(handlers.NewTerm(os.Stderr, handlers.WithTermTimeLayout(logs.NanoLayout)),
			logs.WithLocation(true),
			logs.WithCreated(true),
			logs.WithLevels(logs.AllLevels()...),
		)
	}
	if o.Negotiation == nil {
		o.Negotiation = web.NewNegotiation(language.English, nil).
			AddCodec(codecs.NewJSON(), header.JSON, "application/problem+json", "", negotiation.PatchKindNone).
			AddCodec(codecs.NewXML(), header.XML, "application/problem+xml", "", negotiation.PatchKindNone)
	}

	return o
}

func newService(a *assert.Assertion, name string, reg registry.Registry, c cache.Driver) (*web.Server, startuptest.Startup) {
	startup := startuptest.NewHTTPServerStartup(a, false)
	srv, err := NewService(name, "0.1.0", newOptions(a, &Options{
		Cache:    c,
		Startup:  startup,
		Registry: reg,
		Peer:     selector.NewPeer(startup.URL()),
	}))
	a.NotError(err).NotNil(srv)

	return srv, startup
}

func TestNewService(t *testing.T) {
	a := assert.New(t, false)

	// Registry 和 Peer 是空的
	srv, err := NewService("app", "0.1.0", newOptions(a, nil))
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
	g, err := NewGateway("app", "0.1.0", newOptions(a, nil))
	a.Equal(err, newParamError("o", locales.NewFieldError("Mapper", locales.CanNotBeEmpty))).Nil(g)

	sg := startuptest.NewServerStartup(a)
	g, err = NewGateway("app", "0.1.0", newOptions(a, &Options{
		Cache:    c,
		Startup:  sg,
		Registry: reg,
		Mapper: map[string]mux.Matcher{
			"s1": mux.NewPathVersion("", "/s1"),
			"s2": mux.NewPathVersion("", "/s2"),
		},
	}))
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
