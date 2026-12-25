// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package jsonp

import (
	"net/http"
	"sync"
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
	once = &sync.Once{} // 防止 go test 在 -count 大于 1 的情况下失败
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
}
