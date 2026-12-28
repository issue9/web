// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package sse

import (
	sj "encoding/json/v2"
	"net/http"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/issue9/logs/v8"
	"github.com/issue9/logs/v8/handlers"
	"github.com/issue9/mux/v10/header"
	"golang.org/x/text/language"

	"github.com/issue9/web"
	"github.com/issue9/web/internal/bufpool"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/negotiation/codecs"
	"github.com/issue9/web/problems"
	"github.com/issue9/web/server"
	"github.com/issue9/web/startuptest"
)

func TestServer(t *testing.T) {
	a := assert.New(t, false)
	ts := startuptest.NewHTTPServerStartup(a, false)
	mt := codecs.NewMediaType(codecs.NewJSON[*web.Context](), header.JSON, "", "", negotiation.PatchKindNone)
	s, err := server.NewHTTP("test",
		server.WithVersion("1.0.0"),
		server.WithStartup(ts),
		server.WithNegotiation(web.NewNegotiation(language.SimplifiedChinese, nil).AddMediaType(mt)),
		server.WithLogs(
			handlers.NewTerm(os.Stderr, handlers.WithTermTimeLayout(logs.MicroLayout)),
			logs.WithCreated(true),
			logs.WithLevels(logs.AllLevels()...),
		),
	)
	a.NotError(err).NotNil(s)
	e := NewServer[int64](s, 50*time.Millisecond, 5*time.Second, 10, web.StringPhrase("sse"))
	a.NotNil(e)
	s.Routers().New("default", nil).Get("/event/{id}", func(ctx *web.Context) web.Responser {
		id, resp := ctx.PathInt64("id", problems.BadRequest)
		if resp != nil {
			return resp
		}

		a.Equal(0, e.Len())

		src, wait := e.NewSource(id, ctx)
		src.Sent([]string{"connect", strconv.FormatInt(id, 10)}, "", "1")
		time.Sleep(time.Microsecond * 500)

		event := src.NewEvent("event", func(v any) ([]byte, error) { return sj.Marshal(v) })
		a.NotError(event.Sent(1))
		time.Sleep(time.Microsecond * 500)
		a.NotError(event.Sent(&struct{ ID int }{ID: 5}))

		a.Equal(1, e.Len())
		wait()
		return nil
	})

	defer startuptest.Run(a, s)()
	a.Equal(0, e.Len())

	time.AfterFunc(500*time.Millisecond, func() {
		a.Nil(e.Get(100))
		a.NotNil(e.Get(5)) // 需要有人访问 /events/{id} 之后才有值
		s.Close(500 * time.Millisecond)
	})

	ts.Get("/event/5").
		Header(header.Accept, header.JSON).
		Header(header.AcceptEncoding, "").
		Do().
		Status(http.StatusOK).
		StringBody(`data:connect
data:5
id:1
retry:50

data:1
event:event
retry:50

data:{"ID":5}
event:event
retry:50

`)
}

func TestServer_keepAlive(t *testing.T) {
	a := assert.New(t, false)

	srv := &Server[string]{keepAliveDur: 10 * time.Millisecond}
	src := &Source{
		buf:  make(chan *bufpool.Buffer, 1),
		exit: make(chan struct{}),
		done: make(chan struct{}),
	}
	now := time.Now()
	src.last.Store(now.UnixNano())

	// 未超过心跳间隔，不应发送心跳
	srv.keepAliveSource(src, now.Add(5*time.Millisecond))
	a.Equal(len(src.buf), 0)

	// 超过心跳间隔，应发送心跳注释行
	srv.keepAliveSource(src, now.Add(20*time.Millisecond))
	a.Equal(len(src.buf), 1)
	b := <-src.buf
	a.Equal(b.String(), ":\n\n")
	b.Free()

	// done 关闭后不再发送，也不应 panic
	close(src.done)
	srv.keepAliveSource(src, now.Add(time.Second))
	a.Equal(len(src.buf), 0)
}

func TestSource_SentAfterDone(t *testing.T) {
	a := assert.New(t, false)

	src := &Source{
		buf:  make(chan *bufpool.Buffer, 1),
		exit: make(chan struct{}),
		done: make(chan struct{}),
	}
	close(src.done)
	src.Sent([]string{"data"}, "", "") // 不应 panic 或阻塞
	a.Equal(len(src.buf), 0)

	src.Close()
	src.Close() // 幂等，不应 panic
}

func TestSource_LastEventID(t *testing.T) {
	s := &Source{lastID: "100"}

	const n = 100
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range n {
			s.resetLastEventID()
		}
	}()
	go func() {
		defer wg.Done()
		for range n {
			_ = s.LastEventID()
		}
	}()
	wg.Wait()
}

func TestSource_bytes(t *testing.T) {
	a := assert.New(t, false)
	s := &Source{}

	a.PanicString(func() {
		s.bytes(nil, "", "")
	}, "data 不能为空")

	a.Equal(s.bytes([]string{"111"}, "", "").String(), "data:111\n\n").
		Equal(s.bytes([]string{"111", "222"}, "", "").String(), "data:111\ndata:222\n\n").
		Equal(s.bytes([]string{"111", "222"}, "event", "").String(), "data:111\ndata:222\nevent:event\n\n").
		Equal(s.bytes([]string{"111", "222"}, "event", "1").String(), "data:111\ndata:222\nevent:event\nid:1\n\n")

	s.retry = "30"
	a.Equal(s.bytes([]string{"111", " 222"}, "event", " 1").String(), "data:111\ndata: 222\nevent:event\nid: 1\nretry:30\n\n")
}
