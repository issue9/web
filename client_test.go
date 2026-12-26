// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/issue9/mux/v10/header"

	"github.com/issue9/web/client"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/negotiation/codecs"
	"github.com/issue9/web/problems"
	"github.com/issue9/web/selector"
)

func TestServer_NewClient(t *testing.T) {
	a := assert.New(t, false)

	s := newTestServer(a, false)
	defer s.Run()()
	defer s.Close(500 * time.Millisecond)

	s.Routers().New("default", nil).Get("/get", func(ctx *Context) Responser {
		return OK(&object{Name: "name"})
	}).Post("/post", func(ctx *Context) Responser {
		obj := &object{}
		if resp := ctx.Read(true, obj, problems.BadRequest); resp != nil {
			return resp
		}
		if obj.Name != "name" {
			return ctx.Problem(problems.BadRequest).WithExtensions(&object{Name: "name"})
		}
		return OK(obj)
	})

	sel := selector.NewRoundRobin(false, 1)
	sel.Update(selector.NewPeer(s.st.URL))
	mt := negotiation.NewMediaType(codecs.NewJSON[client.Context](), header.JSON, "application/problem+json", "", negotiation.PatchKindNone)
	c := s.NewClient(s.st.Client, sel, mt)
	a.NotNil(c)

	ctx := context.Background()
	resp, p, err := c.Get[object, any](ctx, "/get")
	a.NotError(err).
		Equal(resp, &object{Name: "name"}).
		Nil(p)

	resp, p, err = c.Delete[object, any](ctx, "/get")
	a.NotError(err).
		Zero(resp).
		NotNil(p).
		Equal(p.Type, problems.AboutBlank).
		Equal(p.Status, http.StatusMethodNotAllowed)

	resp, p, err = c.Post[object, any](ctx, "/post", nil)
	a.NotError(err).
		Zero(resp).
		NotNil(p).
		Equal(p.Type, problems.AboutBlank).
		Nil(p.Extensions)

	// 指定具体的 E 类型可获得类型安全的 Extensions
	resp, typedProblem, err := c.Post[object, *object](ctx, "/post", &object{Age: 1, Name: "invalid"})
	a.NotError(err).
		Zero(resp).
		NotNil(typedProblem).
		Equal(typedProblem.Type, problems.AboutBlank).
		Equal(typedProblem.Extensions, &object{Name: "name"})

	resp, p, err = c.Post[object, any](ctx, "/post", &object{Age: 1, Name: "name"})
	a.NotError(err).
		Nil(p).
		Equal(resp, &object{Age: 1, Name: "name"})

	resp, p, err = c.Patch[object, any](ctx, "/not-exists", nil)
	a.NotError(err).
		Zero(resp).
		NotNil(p).
		Equal(p.Type, problems.AboutBlank)
}
