// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package client

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/issue9/mux/v10/header"
	"golang.org/x/text/language"

	"github.com/issue9/web/internal/qheader"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/negotiation/codecs"
	"github.com/issue9/web/negotiation/compressors"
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

func TestMediaTypeAccept(t *testing.T) {
	a := assert.New(t, false)

	mt := negotiation.NewMediaType(codecs.NewCBOR[Context](), header.CBOR, "", "", negotiation.PatchKindNone)
	a.Equal(mediaTypeAccept(mt), header.CBOR)

	mt = negotiation.NewMediaType(codecs.NewCBOR[Context](), header.CBOR, "application/problem+cbor", "", negotiation.PatchKindNone)
	a.Equal(mediaTypeAccept(mt), header.CBOR+",application/problem+cbor")
}

func TestNewClient(t *testing.T) {
	a := assert.New(t, false)
	nego := initNegotiation(a)
	sel := selector.NewRoundRobin(false, 1)
	sel.Update(selector.NewPeer("https://example.com"))
	mt := newMediaType()

	a.Panic(func() { NewClient(nil, nil, sel, mt, "", nil) }, "参数 nego 不能为 nil")
	a.Panic(func() { NewClient(nil, nego, nil, mt, "", nil) }, "参数 s 不能为 nil")
	a.Panic(func() { NewClient(nil, nego, sel, nil, "", nil) }, "参数 mt 不能为 nil")
	a.Panic(func() { NewClient(nil, nego, sel, mt, header.XRequestID, nil) }, "当前 requestIDKey 不为空时 requestIDGen 也不能为空")
	a.NotNil(NewClient(nil, nego, sel, mt, "", nil))
}

func TestClient_URL(t *testing.T) {
	a := assert.New(t, false)
	nego := initNegotiation(a)

	sel := selector.NewRoundRobin(false, 1)
	sel.Update(selector.NewPeer("https://example.com/"))
	c := NewClient(nil, nego, sel, newMediaType(), "", nil)

	u, err := c.URL("get")
	a.NotError(err).Equal(u, "https://example.com/get")

	u, err = c.URL("/get")
	a.NotError(err).Equal(u, "https://example.com/get")

	u, err = c.URL("")
	a.NotError(err).Equal(u, "https://example.com")

	u, err = c.URL("?a=b")
	a.NotError(err).Equal(u, "https://example.com?a=b")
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

	req, err := c.NewRequest(context.Background(), http.MethodPost, "/post", &object{Age: 11})
	a.NotError(err).NotNil(req).
		Equal(req.Header.Get(header.Accept), mediaTypeAccept(mt)).
		Equal(req.Header.Get(header.XRequestID), "123").
		Equal(req.Header.Get(header.AcceptEncoding), header.Identity).
		Equal(req.Header.Get(header.ContentType), qheader.BuildContentType(header.JSON, header.UTF8))

	// ctx 为 nil 时采用 context.Background()，不应 panic
	req, err = c.NewRequest(nil, http.MethodPost, "/post", nil)
	a.NotError(err).NotNil(req)

	// 配置了压缩器时，应直接使用协商生成的 Accept-Encoding 报头
	nego.AddCompressor(compressors.NewGzip(8), header.JSON)
	req, err = c.NewRequest(context.Background(), http.MethodPost, "/post", &object{Age: 11})
	a.NotError(err).NotNil(req).
		Equal(req.Header.Get(header.AcceptEncoding), nego.AcceptEncodingHeader())
}

func TestClient_Context(t *testing.T) {
	a := assert.New(t, false)
	nego := initNegotiation(a)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(header.ContentType, qheader.BuildContentType(header.JSON, header.UTF8))
		<-r.Context().Done()
	}))
	defer srv.Close()

	sel := selector.NewRoundRobin(false, 1)
	sel.Update(selector.NewPeer(srv.URL))
	c := NewClient(srv.Client(), nego, sel, newMediaType(), "", nil)

	t.Run("cancel", func(*testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, _, err := c.Get[object, any](ctx, "/slow")
		a.ErrorIs(err, context.Canceled)
	})

	t.Run("timeout", func(*testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		_, _, err := c.Get[object, any](ctx, "/slow")
		a.ErrorIs(err, context.DeadlineExceeded)
	})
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

	t.Run("empty-body-problem", func(*testing.T) {
		resp := &http.Response{
			Header:        http.Header{},
			StatusCode:    http.StatusBadRequest,
			ContentLength: 0,
		}
		res, problem, err := c.ParseResponse[object, any](resp)
		a.NotError(err).Nil(res).NotNil(problem).
			Equal(problem.Status, http.StatusBadRequest)
	})

	t.Run("nil-body", func(*testing.T) {
		resp := &http.Response{
			Header:        http.Header{},
			StatusCode:    http.StatusNoContent,
			ContentLength: -1,
		}
		res, problem, err := c.ParseResponse[object, any](resp)
		a.NotError(err).Nil(res).Nil(problem)

		resp.StatusCode = http.StatusNotFound
		res, problem, err = c.ParseResponse[object, any](resp)
		a.NotError(err).Nil(res).NotNil(problem).
			Equal(problem.Status, http.StatusNotFound)
	})

	// chunked 编码的空响应：ContentLength == -1 但 Body 非 nil 且无内容
	t.Run("chunked-empty-body", func(*testing.T) {
		resp := &http.Response{
			Header:        http.Header{},
			Body:          io.NopCloser(bytes.NewReader(nil)),
			StatusCode:    http.StatusOK,
			ContentLength: -1,
		}
		resp.Header.Set(header.ContentType, qheader.BuildContentType(header.JSON, header.UTF8))

		res, problem, err := c.ParseResponse[object, any](resp)
		a.NotError(err).Nil(res).Nil(problem)

		resp.StatusCode = http.StatusBadRequest
		res, problem, err = c.ParseResponse[object, any](resp)
		a.NotError(err).Nil(res).NotNil(problem).
			Equal(problem.Status, http.StatusBadRequest)
	})

	// chunked 编码的非空响应：ContentLength == -1 时仍须解析正文
	t.Run("chunked-non-empty-body", func(*testing.T) {
		data, err := json.Marshal(&object{Age: 11})
		a.NotError(err).NotNil(data)
		resp := &http.Response{
			Header:        http.Header{},
			Body:          io.NopCloser(bytes.NewReader(data)),
			StatusCode:    http.StatusOK,
			ContentLength: -1,
		}
		resp.Header.Set(header.ContentType, qheader.BuildContentType(header.JSON, header.UTF8))

		res, problem, err := c.ParseResponse[object, any](resp)
		a.NotError(err).Nil(problem).NotNil(res).
			Equal(res.Age, 11)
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

	t.Run("unmatched-content-type", func(*testing.T) {
		resp := &http.Response{
			Header:        http.Header{},
			Body:          io.NopCloser(bytes.NewBufferString(`{"name":"name"}`)),
			StatusCode:    http.StatusOK,
			ContentLength: 15,
		}
		resp.Header.Set(header.ContentType, qheader.BuildContentType(header.XML, header.UTF8))

		rsp, problem, err := c.ParseResponse[object, any](resp)
		a.Error(err).Nil(rsp).Nil(problem)
	})

	t.Run("problem-content-type", func(*testing.T) {
		problemMT := negotiation.NewMediaType(codecs.NewJSON[Context](), header.JSON, "application/problem+json", "", negotiation.PatchKindNone)
		pc := NewClient(nil, nego, sel, problemMT, "", nil)

		p := &Problem[any]{
			Type:   problems.AboutBlank,
			Title:  "bad request",
			Status: http.StatusBadRequest,
		}
		data, err := json.Marshal(p)
		a.NotError(err).NotNil(data)

		resp := &http.Response{
			Header:        http.Header{},
			Body:          io.NopCloser(bytes.NewBuffer(data)),
			StatusCode:    http.StatusBadRequest,
			ContentLength: int64(len(data)),
		}
		resp.Header.Set(header.ContentType, qheader.BuildContentType("application/problem+json", header.UTF8))

		rsp, problem, err := pc.ParseResponse[object, any](resp)
		a.NotError(err).Nil(rsp).NotNil(problem).
			Equal(problem.Status, http.StatusBadRequest)
	})
}
