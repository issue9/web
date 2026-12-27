// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package sse

import (
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/issue9/logs/v8"
	"github.com/issue9/logs/v8/handlers"
	"github.com/issue9/mux/v10/header"
	"golang.org/x/text/language"

	"github.com/issue9/web"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/negotiation/codecs"
	"github.com/issue9/web/problems"
	"github.com/issue9/web/server"
	"github.com/issue9/web/startuptest"
)

func TestMessage_append(t *testing.T) {
	a := assert.New(t, false)

	m := newEmptyMessage()
	a.NotError(m.append("data:abc")).
		Equal(m.Data, []string{"abc"})

	m = newEmptyMessage()
	a.NotError(m.append("data:abc")).
		NotError(m.append("data:abc")).
		Equal(m.Data, []string{"abc", "abc"})

	m = newEmptyMessage()
	a.NotError(m.append("event:abc")).
		Equal(m.Event, "abc")

	m = newEmptyMessage()
	a.NotError(m.append("event:abc")).
		NotError(m.append("id: 123")).
		Equal(m.Event, "abc").
		Equal(m.ID, " 123")

	m = newEmptyMessage()
	a.NotError(m.append("event:abc")).
		NotError(m.append("id: 123")).
		NotError(m.append("retry: 123")).
		Equal(m.Event, "abc").
		Equal(m.ID, " 123").
		Equal(m.Retry, 123)
}

func TestOnMessage(t *testing.T) {
	a := assert.New(t, false)
	ts := startuptest.NewHTTPServerStartup(a, false)
	mt := codecs.NewMediaType(codecs.NewNOP[*web.Context](), Mimetype, Mimetype, "", negotiation.PatchKindNone)
	s, err := server.NewHTTP("test",
		server.WithVersion("1.0.0"),
		server.WithStartup(ts),
		server.WithNegotiation(web.NewNegotiation(language.SimplifiedChinese, nil).AddMediaType(mt)),
		server.WithLogs(handlers.NewTerm(os.Stderr, handlers.WithTermTimeLayout(logs.MicroLayout)), logs.WithCreated(true)),
	)
	a.NotError(err).NotNil(s)
	e := NewServer[int64](s, 50*time.Millisecond, 5*time.Second, 10, web.StringPhrase("sse"))
	a.NotNil(e)
	s.Routers().New("default", nil).Get("/event/{id}", func(ctx *web.Context) web.Responser {
		id, resp := ctx.PathInt64("id", problems.BadRequest)
		if resp != nil {
			return resp
		}

		s, wait := e.NewSource(id, ctx)
		s.Sent([]string{"connect", strconv.FormatInt(id, 10)}, "", "1")
		time.Sleep(time.Microsecond * 500)

		event := s.NewEvent("event", func(v any) ([]byte, error) { return json.Marshal(v) })
		a.NotError(event.Sent(1))
		time.Sleep(time.Microsecond * 500)
		a.NotError(event.Sent(&struct{ ID int }{ID: 5}))

		wait()
		return nil
	})

	defer startuptest.Run(a, s)()
	defer s.Close(500 * time.Millisecond)

	// get /event/5

	a.Equal(0, e.Len())
	msg5 := make(chan *Message, 10)
	ctx, cancel1 := context.WithCancel(s)
	defer cancel1()
	err = OnMessage(ctx, s.Logs().ERROR(), ts.URL()+"/event/5", ts.Client(), msg5)
	a.NotError(err).Equal(1, e.Len())

	a.Equal(<-msg5, &Message{Data: []string{"connect", "5"}, ID: "1", Retry: 50}).
		Equal(<-msg5, &Message{Data: []string{"1"}, Event: "event", Retry: 50}).
		Equal(<-msg5, &Message{Data: []string{"{\"ID\":5}"}, Event: "event", Retry: 50})

	// get /event/6

	msg6 := make(chan *Message, 10)
	ctx, cancel2 := context.WithCancel(s)
	defer cancel2()
	err = OnMessage(ctx, s.Logs().ERROR(), ts.URL()+"/event/6", ts.Client(), msg6)
	a.NotError(err).Equal(2, e.Len())

	a.Equal(<-msg6, &Message{Data: []string{"connect", "6"}, ID: "1", Retry: 50}).
		Equal(<-msg6, &Message{Data: []string{"1"}, Event: "event", Retry: 50}).
		Equal(<-msg6, &Message{Data: []string{"{\"ID\":5}"}, Event: "event", Retry: 50})

	// server event

	event := e.NewEvent("se", func(v any) ([]byte, error) { return json.Marshal(v) })
	event.Sent(func(sid int64, lastID string) any {
		return &struct {
			ID     int64
			LastID string
		}{ID: sid, LastID: lastID}
	})

	a.Equal(<-msg5, &Message{Data: []string{"{\"ID\":5,\"LastID\":\"\"}"}, Event: "se", Retry: 50}).
		Equal(<-msg6, &Message{Data: []string{"{\"ID\":6,\"LastID\":\"\"}"}, Event: "se", Retry: 50})
}

func TestOnMessage_statusAndEOF(t *testing.T) {
	a := assert.New(t, false)
	l := logs.New(handlers.NewTerm(io.Discard)).ERROR()

	// 非 200 状态码应返回错误，且不启动 goroutine。
	ts404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts404.Close()
	msg := make(chan *Message, 2)
	a.Error(OnMessage(context.Background(), l, ts404.URL, ts404.Client(), msg))

	// 服务端发送一条完整消息后关闭连接，应当只投递这一条消息，
	// 之后不再投递空消息。
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(header.ContentType, Mimetype)
		_, _ = io.WriteString(w, "data:hello\n\n")
	}))
	defer ts.Close()

	msg = make(chan *Message, 2)
	a.NotError(OnMessage(context.Background(), l, ts.URL, ts.Client(), msg))
	select {
	case m := <-msg:
		a.Equal(m.Data, []string{"hello"})
		m.Free()
	case <-time.After(time.Second):
		t.Fatal("未收到消息")
	}

	select {
	case m := <-msg:
		t.Errorf("EOF 后不应再投递消息: %#v", m)
	case <-time.After(100 * time.Millisecond):
	}
}
