// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package html_test

import (
	"os"
	"testing"

	"github.com/issue9/assert/v6"
	"github.com/issue9/logs/v8"
	"github.com/issue9/logs/v8/handlers"
	"github.com/issue9/mux/v10/header"
	"golang.org/x/text/language"

	"github.com/issue9/web"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/negotiation/codecs/html"
	"github.com/issue9/web/server"
	"github.com/issue9/web/startuptest"
)

func newServer(a *assert.Assertion, lang string, h *html.HTML) (*web.Server, startuptest.Startup) {
	ts := startuptest.NewTestServerStartup(a)
	mt := negotiation.NewMediaType(h, "text/html", "", "", negotiation.PatchKindNone)
	s, err := server.NewHTTP("test", "1.0.0", &server.Options{
		Startup:     ts,
		Negotiation: web.NewNegotiation(language.MustParse(lang), nil).AddMediaType(mt),
		Logs:        logs.New(handlers.NewTerm(os.Stderr, nil, "")),
	})
	a.NotError(err).NotNil(s)

	// locale
	b := s.Negotiation().Catalog()
	a.NotError(b.SetString(language.Und, "lang", "und"))
	a.NotError(b.SetString(language.MustParse("cmn-hans"), "lang", "hans"))
	a.NotError(b.SetString(language.MustParse("cmn-hant"), "lang", "hant"))

	return s, ts
}

func TestHTML_Install(t *testing.T) {
	a := assert.New(t, false)
	h := html.New()
	h.Install(nil, nil, "*.tpl", os.DirFS("./testdata/view"))
	s, ts := newServer(a, "und", h) // und 被解析为 language.Und，将会尝试读取系统的本地化信息

	type obj struct {
		XMLName struct{} `html:"t"`
	}

	r := s.Routers().New("def", nil)
	r.Get("/path", func(ctx *web.Context) web.Responser {
		return web.ResponserFunc(func(ctx *web.Context) { ctx.Render(200, &obj{}) })
	})

	ts.Get("/path").
		Header(header.AcceptLanguage, "cmn-hans").
		Header(header.Accept, header.HTML).
		Do().
		Status(200).
		StringBody("\n<div>hans</div>\n<div>hans</div>\n")

	ts.Get("/path").
		Header(header.AcceptLanguage, "zh-hant").
		Header(header.Accept, header.HTML).
		Do().
		Status(200).
		StringBody("\n<div>hant</div>\n<div>hans</div>\n")
}

func TestInstall_withLocalized(t *testing.T) {
	localized := map[language.Tag]string{language.SimplifiedChinese: "cmn-hans", language.TraditionalChinese: "cmn-hant", language.Und: "cmn-hans"}
	a := assert.New(t, false)
	h := html.New()
	h.Install(nil, localized, "*.tpl", os.DirFS("./testdata/dir"))
	s, ts := newServer(a, "cmn-hans", h)

	type obj struct {
		XMLName struct{} `html:"t"`
	}

	r := s.Routers().New("def", nil)
	r.Get("/path", func(ctx *web.Context) web.Responser {
		return web.ResponserFunc(func(ctx *web.Context) { ctx.Render(200, &obj{}) })
	})
	ts.Get("/path").
		Header(header.AcceptLanguage, "cmn-hans").
		Header(header.Accept, header.HTML).
		Do().
		Status(200).
		StringBody("\n<div>hans简</div>\n<div>hans</div>\n")

	ts.Get("/path").
		Header(header.AcceptLanguage, "cmn-hant").
		Header(header.Accept, header.HTML).
		Do().
		Status(200).
		StringBody("\n<div>hant繁</div>\n<div>hans</div>\n")
}
