// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package sse

import (
	"context"
	"errors"
	"iter"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/issue9/mux/v10/header"
	"github.com/puzpuzpuz/xsync/v4"

	"github.com/issue9/web"
	"github.com/issue9/web/internal/bufpool"
	"github.com/issue9/web/internal/qheader"
)

type (
	// Server SSE 服务端
	//
	// T 表示用于区分不同事件源的 ID，比如按用户区分，
	// 那么该类型可能是 int64 类型的用户 ID 值。
	Server[T comparable] struct {
		bufCap       int
		s            *web.Server
		retry        string
		sources      *xsync.Map[T, *Source]
		keepAliveDur time.Duration
	}

	Source struct {
		last atomic.Int64 // 最近一次成功发送数据的 UnixNano

		lastID    string
		lastIDMux sync.RWMutex // 保护 lastID 在 connect 与 LastEventID 之间的读写
		retry     string
		buf       chan *bufpool.Buffer
		exit      chan struct{}
		done      chan struct{} // connect 退出后关闭，用于唤醒 wait 及阻止继续发送

		closeOnce sync.Once
	}

	SourceEvent struct {
		source  *Source
		name    string
		marshal MarshalFunc
	}

	ServerEvent[T comparable] struct {
		server  *Server[T]
		name    string
		marshal MarshalFunc
	}

	MarshalFunc = func(any) ([]byte, error)
)

// NewServer 将 [Server] 注册为 [web.Server.Services] 服务并返回
//
// retry 表示反馈给用户的 retry 字段，可以为零值，表示不需要输出该字段；
// keepAlive 表示心跳包的发送时间间隔，如果小于等于零，表示不会发送；
// bufCap 每个 SSE 队列可缓存的数据，超过此数量，调用的 Sent 将被阻塞；
// desc 对该 SSE 服务的描述；
func NewServer[T comparable](s *web.Server, retry, keepAlive time.Duration, bufCap int, desc web.LocaleStringer) *Server[T] {
	srv := &Server[T]{
		bufCap:       bufCap,
		s:            s,
		retry:        strconv.FormatInt(retry.Milliseconds(), 10),
		sources:      xsync.NewMap[T, *Source](),
		keepAliveDur: keepAlive,
	}

	s.Services().AddFunc(desc, srv.serve)
	if keepAlive > 0 {
		s.Services().AddTicker(web.Phrase("keep alive for %s", desc), srv.keepAlive, keepAlive, false)
	}

	return srv
}

func (srv *Server[T]) keepAlive(now time.Time) error {
	for _, v := range srv.Sources() {
		srv.keepAliveSource(v, now)
	}
	return nil
}

func (srv *Server[T]) keepAliveSource(v *Source, now time.Time) {
	select {
	case <-v.done:
		return
	default:
	}

	// 距离上次发送数据已超过心跳间隔，才发送心跳包。
	if now.UnixNano()-v.last.Load() < srv.keepAliveDur.Nanoseconds() {
		return
	}

	b := bufpool.New()
	b.AppendBytes(':', '\n', '\n')
	select {
	case <-v.done:
		b.Free()
	case v.buf <- b:
	}
}

func (srv *Server[T]) serve(ctx context.Context) error {
	<-ctx.Done()

	srv.sources.Range(func(_ T, v *Source) bool {
		v.Close() // 此操作最终会从 srv.sources 中删除
		return true
	})
	return ctx.Err()
}

// Len 当前链接的数量
func (srv *Server[T]) Len() (size int) { return srv.sources.Size() }

// Get 返回指定 sid 的事件源
//
// 仅在 [Server.NewSource] 执行之后，此函数才能返回非空值。
func (srv *Server[T]) Get(sid T) *Source {
	if v, found := srv.sources.Load(sid); found {
		return v
	}
	return nil
}

// NewSource 声明新的事件源
//
// NOTE: 只有采用此方法声明之后，才有可能通过 [Server.Get] 获取实例。
// sid 表示是事件源的唯一 ID，如果事件是根据用户进行区分的，那么该值应该是表示用户的 ID 值；
// wait 当前 s 退出时，wait 才会返回，可以在 [web.Handler] 中阻止路由退出导致的 ctx 被回收。
func (srv *Server[T]) NewSource(sid T, ctx *web.Context) (s *Source, wait func()) {
	if ss, found := srv.sources.LoadAndDelete(sid); found {
		ss.Close()
	}

	s = &Source{
		lastID: ctx.Request().Header.Get(header.LastEventID),
		retry:  srv.retry,
		buf:    make(chan *bufpool.Buffer, srv.bufCap),
		exit:   make(chan struct{}),
		done:   make(chan struct{}),
	}
	s.last.Store(ctx.Begin().UnixNano())
	srv.sources.Store(sid, s)

	go func() {
		s.connect(ctx)          // 阻塞，出错退出
		close(s.done)           // 唤醒 wait，并阻止 Sent/keepAlive 继续向 buf 发送
		srv.sources.Delete(sid) // 如果 connect 返回，说明断开了连接，删除 sources 中的记录。
	}()
	return s, s.wait
}

// 和客户端进行连接，如果返回，则表示连接被关闭。
func (s *Source) connect(ctx *web.Context) {
	ctx.Header().Set(header.ContentType, qheader.BuildContentType(Mimetype, header.UTF8))
	ctx.Header().Set(header.ContentLength, "0")
	ctx.Header().Set(header.CacheControl, header.NoCache)
	ctx.Header().Set(header.Connection, header.KeepAlive)
	ctx.WriteHeader(http.StatusOK) // 根据标准，就是 200。

	rc := http.NewResponseController(ctx)
	for {
		select {
		case <-ctx.Request().Context().Done():
			return
		case <-s.exit: // 由 Source.Close 触发
			return
		case buf := <-s.buf:
			s.resetLastEventID()

			if _, err := ctx.Write(buf.Bytes()); err != nil {
				buf.Free()
				ctx.Logs().ERROR().Error(err)
				return // 出错即退出，由客户端自行重连。
			}

			if err := rc.Flush(); err != nil {
				buf.Free()
				if errors.Is(err, http.ErrNotSupported) {
					panic(err) // 不支持功能，直接 panic
				}
				ctx.Logs().ERROR().Error(err)
				return // 出错即退出，由客户端自行重连。
			}

			buf.Free()
			s.last.Store(time.Now().UnixNano())
		}
	}
}

func (srv *Server[T]) Sources() iter.Seq2[T, *Source] {
	return func(yield func(T, *Source) bool) {
		srv.sources.Range(func(key T, value *Source) bool {
			return yield(key, value)
		})
	}
}

// NewEvent 声明具有统一编码方式的事件派发对象
//
// name 表示事件名称，最终输出为 event 字段；
// marshal 表示 data 字段的编码方式；
func (srv *Server[T]) NewEvent(name string, marshal MarshalFunc) *ServerEvent[T] {
	return &ServerEvent[T]{
		server:  srv,
		name:    name,
		marshal: marshal,
	}
}

// Sent 向所有注册的 [Source] 发送由 f 生成的对象
func (e *ServerEvent[T]) Sent(f func(sid T, lastEventID string) any) {
	for sid, s := range e.server.Sources() {
		data, err := e.marshal(f(sid, s.LastEventID()))
		if err != nil {
			e.server.s.Logs().ERROR().Error(err)
			return
		}

		s.Sent(strings.Split(string(data), "\n"), e.name, "")
	}
}

// Server 关联的 [Server] 对象
func (e *ServerEvent[T]) Server() *Server[T] { return e.server }

// LastEventID 客户端提交的报头 Last-Event-ID 值
//
// 当此值不为空时表示该链接刚从客户端重新连接上。
// 有新内容发送给客户端之后，该值会被重置为空。
func (s *Source) LastEventID() string {
	s.lastIDMux.RLock()
	defer s.lastIDMux.RUnlock()
	return s.lastID
}

func (s *Source) resetLastEventID() {
	s.lastIDMux.Lock()
	s.lastID = ""
	s.lastIDMux.Unlock()
}

// Sent 发送消息
//
// id 和 event 都可以为空，表示不需要这些值；
func (s *Source) Sent(data []string, event, id string) {
	select {
	case <-s.done:
		return
	default:
	}

	b := s.bytes(data, event, id)
	select {
	case <-s.done:
		b.Free()
	case s.buf <- b:
	}
}

func (s *Source) bytes(data []string, event, id string) *bufpool.Buffer {
	if len(data) == 0 {
		panic("data 不能为空")
	}

	w := bufpool.New()
	for _, line := range data {
		w.AppendString("data:")
		w.AppendString(line)
		w.AppendBytes('\n')
	}
	if event != "" {
		w.AppendString("event:")
		w.AppendString(event)
		w.AppendBytes('\n')
	}
	if id != "" {
		w.AppendString("id:")
		w.AppendString(id)
		w.AppendBytes('\n')
	}

	if s.retry != "" {
		w.AppendString("retry:")
		w.AppendString(s.retry)
		w.AppendBytes('\n')
	}
	w.AppendBytes('\n')

	return w
}

// Close 关闭当前事件源
//
// 这将导致关联的 [Server.NewSource] 的 wait 直接返回。
func (s *Source) Close() { s.closeOnce.Do(func() { close(s.exit) }) }

func (s *Source) wait() { <-s.done }

// NewEvent 声明具有统一编码方式的事件派发对象
//
// name 表示事件名称，最终输出为 event 字段；
// marshal 表示 data 字段的编码方式；
func (s *Source) NewEvent(name string, marshal MarshalFunc) *SourceEvent {
	return &SourceEvent{name: name, marshal: marshal, source: s}
}

func (e *SourceEvent) Sent(obj any) error {
	data, err := e.marshal(obj)
	if err != nil {
		return err
	}

	e.source.Sent(strings.Split(string(data), "\n"), e.name, "")
	return nil
}

func (e *SourceEvent) Source() *Source { return e.source }
