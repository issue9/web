// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package jsonp

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/issue9/assert/v6"
	"github.com/issue9/mux/v10/header"
	"golang.org/x/text/language"

	"github.com/issue9/web"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/negotiation/codecs"
	"github.com/issue9/web/server"
	"github.com/issue9/web/startuptest"
)

func TestJSONP(t *testing.T) {
	jsonp := New("callback")

	a := assert.New(t, false)
	ts := startuptest.NewTestServerStartup(a)
	mt := codecs.NewMediaType(jsonp, header.Javascript, "", "", negotiation.PatchKindNone)
	s, err := server.NewHTTP("test",
		server.WithVersion("1.0.0"),
		server.WithNegotiation(web.NewNegotiation(language.SimplifiedChinese, nil).AddMediaType(mt)),
		server.WithStartup(ts),
	)
	a.NotError(err).NotNil(s)
	Install(s)

	s.Routers().New("def", nil).Get("/jsonp", func(ctx *web.Context) web.Responser {
		return web.OK("jsonp")
	})

	ts.Get("/jsonp").Header(header.Accept, header.Javascript).Do().
		Status(http.StatusBadRequest).
		BodyEmpty()

	ts.Get("/jsonp?callback=cb").Header(header.Accept, header.Javascript).Do().
		StringBody(`cb("jsonp")`)

	ts.Get("/jsonp?cb=cb").Header(header.Accept, header.Javascript).Do().
		Status(http.StatusBadRequest).
		BodyEmpty()

	// 合法的命名空间回调
	ts.Get("/jsonp?callback=foo.bar_1").Header(header.Accept, header.Javascript).Do().
		StringBody(`foo.bar_1("jsonp")`)

	// 非法回调不得拼入 JS（XSS 注入）
	for _, cb := range []string{"alert(1);//", "foo;bar", "1cb", ".cb", "cb.", "cb..fn", "cb(0)"} {
		ts.Get("/jsonp?callback="+url.QueryEscape(cb)).Header(header.Accept, header.Javascript).Do().
			Status(http.StatusBadRequest).
			BodyEmpty()
	}
}

func TestInstall(t *testing.T) {
	a := assert.New(t, false)
	mt := codecs.NewMediaType(New("callback"), header.Javascript, "", "", negotiation.PatchKindNone)

	// 同一进程内多个 Server 都应各自注册 JSONP 的 Problem 定义。重复调用 Install 也应幂等。
	for range 2 {
		ts := startuptest.NewTestServerStartup(a)
		s, err := server.NewHTTP("test",
			server.WithVersion("1.0.0"),
			server.WithNegotiation(web.NewNegotiation(language.SimplifiedChinese, nil).AddMediaType(mt)),
			server.WithStartup(ts),
		)
		a.NotError(err).NotNil(s)
		Install(s)
		Install(s)

		s.Routers().New("def", nil).Get("/jsonp", func(ctx *web.Context) web.Responser {
			return web.OK("jsonp")
		})

		ts.Get("/jsonp?callback="+url.QueryEscape("alert(1)")).Header(header.Accept, header.Javascript).Do().
			Status(http.StatusBadRequest).BodyEmpty()
		ts.Get("/jsonp?callback=cb").Header(header.Accept, header.Javascript).Do().
			StringBody(`cb("jsonp")`)
	}
}

func TestValidCallback(t *testing.T) {
	a := assert.New(t, false)

	for _, s := range []string{"cb", "foo.bar", "$cb_1", "a.B$c.d0"} {
		a.True(validCallback(s), s)
	}
	for _, s := range []string{"", "1cb", ".cb", "cb.", "cb..fn", "alert(1);//", "a b", "a-b", "a(b)"} {
		a.False(validCallback(s), s)
	}
}
