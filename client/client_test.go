// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package client

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"net/http"
	"strconv"
	"testing"

	"github.com/issue9/assert/v6"
	"github.com/issue9/mux/v10/header"
	"golang.org/x/text/language"

	"github.com/issue9/web/internal/qheader"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/negotiation/codecs"
	"github.com/issue9/web/problems"
	"github.com/issue9/web/selector"
)

type object struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

func initNegotiation(a *assert.Assertion) *negotiation.Negotiation[Context] {
	nego := negotiation.New[Context](language.SimplifiedChinese, nil)
	a.NotNil(nego)
	return nego
}

func newMediaType() *negotiation.MediaType[Context] {
	return negotiation.NewMediaType(codecs.NewJSON[Context](), header.JSON, "", "", negotiation.PatchKindNone)
}

func TestClient_NewRequest(t *testing.T) {
	a := assert.New(t, false)
	nego := initNegotiation(a)

	sel := selector.NewRoundRobin(false, 1)
	sel.Update(selector.NewPeer("https://example.com"))
	mt := newMediaType()
	c := NewClient(nil, nego, sel, mt, header.XRequestID, func() string { return "123" })
	a.NotNil(c).
		NotNil(c.mediaType).
		NotNil(c.Client())

	req, err := c.NewRequest(http.MethodPost, "/post", &object{Age: 11})
	a.NotError(err).NotNil(req).
		Equal(req.Header.Get(header.Accept), mediaTypeAccept(mt)).
		Equal(req.Header.Get(header.XRequestID), "123").
		Equal(req.Header.Get(header.AcceptEncoding), nego.AcceptEncodingHeader()).
		Equal(req.Header.Get(header.ContentType), qheader.BuildContentType(header.JSON, header.UTF8))
}

func TestClient_ParseResponse(t *testing.T) {
	a := assert.New(t, false)
	nego := initNegotiation(a)

	sel := selector.NewRoundRobin(false, 1)
	sel.Update(selector.NewPeer("https://example.com"))
	mt := newMediaType()
	c := NewClient(nil, nego, sel, mt, "", nil)
	a.NotNil(c).
		NotNil(c.mediaType)

	t.Run("empty", func(*testing.T) {
		resp, problem, err := c.ParseResponse[struct{}, any](&http.Response{})
		a.NotError(err).Nil(problem).Nil(resp)
	})

	t.Run("content-length=0", func(*testing.T) {
		resp := &http.Response{
			Header: http.Header{},
		}
		resp.Header.Set(header.ContentLength, "0")
		res, problem, err := c.ParseResponse[any, any](resp)
		a.NotError(err).Nil(res).Nil(problem)
	})

	t.Run("normal", func(*testing.T) {
		h := http.Header{}
		obj := &object{Age: 11}
		data, err := json.Marshal(obj)
		a.NotError(err).NotNil(data)
		body := bytes.NewBuffer(data)

		h.Set(header.ContentLength, strconv.Itoa(body.Len()))
		h.Set(header.ContentType, qheader.BuildContentType(header.JSON, header.UTF8))
		h.Set(header.Accept, header.JSON)
		h.Set(header.AcceptEncoding, "gzip")

		resp := &http.Response{
			Header:        h,
			Body:          io.NopCloser(body),
			StatusCode:    http.StatusOK,
			ContentLength: int64(body.Len()),
		}

		rsp, problem, err := c.ParseResponse[object, any](resp)
		a.NotError(err).Equal(rsp, obj).Nil(problem)
	})

	t.Run("problem", func(*testing.T) {
		p := &Problem[*object]{
			Type:       problems.AboutBlank,
			Title:      "bad request",
			Status:     http.StatusBadRequest,
			Extensions: &object{Name: "name"},
		}
		data, err := json.Marshal(p)
		a.NotError(err).NotNil(data)

		resp := &http.Response{
			Header:        http.Header{},
			Body:          io.NopCloser(bytes.NewBuffer(data)),
			StatusCode:    http.StatusBadRequest,
			ContentLength: int64(len(data)),
		}
		resp.Header.Set(header.ContentType, qheader.BuildContentType(header.JSON, header.UTF8))

		rsp, problem, err := c.ParseResponse[object, *object](resp)
		a.NotError(err).Nil(rsp).NotNil(problem).
			Equal(problem.Type, problems.AboutBlank).
			Equal(problem.Status, http.StatusBadRequest).
			Equal(problem.Extensions, &object{Name: "name"})
	})
}
