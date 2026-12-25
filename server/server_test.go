// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import (
	"os"

	"github.com/issue9/assert/v6"
	"github.com/issue9/cache"
	"github.com/issue9/logs/v8"
	"github.com/issue9/logs/v8/handlers"
	"github.com/issue9/mux/v10/header"
	"golang.org/x/text/language"

	"github.com/issue9/web"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/negotiation/codecs"
	"github.com/issue9/web/selector"
	"github.com/issue9/web/server/registry"
	"github.com/issue9/web/startuptest"
)

func buildHandler(code int) web.HandlerFunc {
	return func(ctx *web.Context) web.Responser {
		return web.ResponserFunc(func(ctx *web.Context) { ctx.Render(code, code) })
	}
}

func newOptions(a *assert.Assertion, o ...Option) []Option {
	if len(o) == 0 {
		nego := web.NewNegotiation(language.English, nil) // 指定不存在的语言
		o = []Option{WithNegotiation(nego), WithStartup(startuptest.NewHTTPServerStartup(a, false))}
	}

	ret := make([]Option, 0, 10)

	// 默认重定向到 os.Stderr
	ret = append(ret, WithLogs(
		handlers.NewTerm(os.Stderr, handlers.WithTermTimeLayout(logs.NanoLayout)),
		logs.WithLocation(true),
		logs.WithCreated(true),
		logs.WithLevels(logs.AllLevels()...),
	),
	)

	ret = append(ret, WithNegotiation(web.NewNegotiation(language.English, nil).
		AddCodec(codecs.NewJSON[*web.Context](), header.JSON, "application/problem+json", "", negotiation.PatchKindNone).
		AddCodec(codecs.NewXML[*web.Context](), header.XML, "application/problem+xml", "", negotiation.PatchKindNone),
	))

	return append(ret, o...)
}

func newService(a *assert.Assertion, name string, reg registry.Registry, c cache.Driver) (*web.Server, startuptest.Startup) {
	startup := startuptest.NewHTTPServerStartup(a, false)
	srv, err := NewService(name, reg, selector.NewPeer(startup.URL()), newOptions(a,
		WithVersion("0.1.0"),
		WithCache(c),
		WithStartup(startup),
	)...)
	a.NotError(err).NotNil(srv)

	return srv, startup
}
