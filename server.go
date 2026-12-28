// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package web

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/issue9/cache"
	"github.com/issue9/config"
	"github.com/issue9/logs/v8/buffer"
	"github.com/issue9/mux/v10"

	"github.com/issue9/web/problems"
)

type (
	// OnExitContextFunc 表示在即将退出 [Context] 时执行的函数类型
	//
	// 其中 ctx 即为当前实例，status 则表示实际输出的状态码。
	OnExitContextFunc = func(ctx *Context, status int)

	// Plugin 附加于 [Server] 的插件
	Plugin interface {
		Plugin(*Server)
	}

	PluginFunc func(*Server)

	// Server 服务接口
	//
	// 创建该接口对象的方法在 [server] 包之下，提供了不同功能的服务对象。
	Server struct {
		baseContext // 多一层包装，可以不让 Context 包装公开。

		startup Startup
		state   atomic.Int32
		id      string
		version string

		location *time.Location
		uptime   time.Time

		requestIDKey string
		nego         *Negotiation
		services     *Services
		problems     *problems.Problems[*Context]
		routers      *Routers
		vars         *sync.Map
		idgen        func() string
		logs         *Logs
		closes       []func() error
		cache        cache.Driver
		exitContexts []OnExitContextFunc
	}
)

// NewServer 创建 [Server]
//
// NOTE: 所有参数都不能省略或空值，调用方需要保证参数的正确性。
// 如果非必要，应该使用 [github.com/issue9/web/server] 下的初始化方法，该包提供了更健壮的初始化方法。
//
// NOTE: trace 指定的是对 TRACE 请求的处理方式，而 [WithTrace] 则表示是否处理 TRACE 请求。
func NewServer(
	id, ver string,
	startup Startup,
	loc *time.Location,
	logs *Logs,
	idgen func() string,
	cache cache.Driver,
	nego *Negotiation,
	requestIDKey string, // 表示客户端提交的 X-Request-ID 报头名
	trace HandlerFunc, // 指定处理 TRACE 请求的方式
	o ...RouterOption,
) *Server {
	ctx, cancel := context.WithCancel(context.Background())

	srv := &Server{
		Context: ctx,
		cancel:  cancel,

		startup: startup,
		id:      id,
		version: ver,

		location: loc,
		uptime:   time.Now().In(loc),

		requestIDKey: requestIDKey,
		nego:         nego,
		problems:     problems.New[*Context](),
		vars:         &sync.Map{},
		idgen:        idgen,
		logs:         logs,
		closes:       make([]func() error, 0, 10),
		cache:        cache,
		exitContexts: make([]OnExitContextFunc, 0, 10),
	}
	srv.initServices()

	o = append(o, withRecovery(srv))
	srv.routers = &Routers{
		g: mux.NewGroup(srv.call,
			notFound,
			trace,
			buildNodeHandle(http.StatusMethodNotAllowed),
			buildNodeHandle(http.StatusOK),
			o...),
	}
	srv.startup.Init(srv.routers.g)

	return srv
}

// Config 当前项目配置文件的管理
func (s *Server) Config() *config.Config { return s.Negotiation().Config() }

// ID 应用的 ID
func (s *Server) ID() string { return s.id }

// Version 应用的版本
func (s *Server) Version() string { return s.version }

// Vars 操纵共享变量的接口
func (s *Server) Vars() *sync.Map { return s.vars }

// Location 服务器的时区信息
func (s *Server) Location() *time.Location { return s.location }

// Now 返回当前时间
//
// 与 [time.Now] 的区别在于 Now 的时间基于 [Server.Location]
func (s *Server) Now() time.Time { return time.Now().In(s.Location()) }

// Uptime 当前服务的运行时间
func (s *Server) Uptime() time.Time { return s.uptime }

// Cache 返回缓存的相关接口
//
// 如果要获得缓存的底层驱动接口，可以将类型转换为 [cache.Driver]，
// 该类型提供了 [cache.Driver.Driver] 方法可以获得相应的对象。
func (s *Server) Cache() cache.Cleanable { return s.cache }

func (s *Server) Negotiation() *Negotiation { return s.nego }

// ParseTime 分析基于当前时区的时间
func (s *Server) ParseTime(layout, value string) (time.Time, error) {
	return time.ParseInLocation(layout, value, s.Location())
}

// UniqueID 生成唯一性的 ID
func (s *Server) UniqueID() string { return s.idgen() }

// OnClose 注册关闭服务时需要执行的函数
//
// 如果参数 f 支持 [context.Context]，可以直接使用 [context.WithCancel] 直接从 Server 订阅关闭事件。
// 而不用通过 OnClose 添加。
//
// NOTE: 按注册的相反顺序执行。
func (s *Server) OnClose(f ...func() error) { s.closes = append(s.closes, f...) }

// OnExitContext 注册在即将退出 [Context] 时需要执行的函数
func (s *Server) OnExitContext(f ...OnExitContextFunc) {
	s.exitContexts = append(s.exitContexts, f...)
}

// Logs 提供日志接口
func (s *Server) Logs() *Logs { return s.logs }

func (s *Server) Value(key any) any {
	if val, found := s.Vars().Load(key); found {
		return val
	}
	return s.baseContext.Context.Value(key)
}

func (f PluginFunc) Plugin(s *Server) { f(s) }

// Use 添加插件
func (s *Server) Use(p ...Plugin) {
	for _, pp := range p {
		pp.Plugin(s)
	}
}

// State 获取当前的状态
//
// 默认状态为 [Stopped]，运行之后为 [Running]，如果由 [Server.Close] 关闭则变为 [Cancelled]
func (s *Server) State() State { return State(s.state.Load()) }

func (s *Server) setState(v State) { s.state.Store(int32(v)) }

// Serve 开始 HTTP 服务
//
// 这是个阻塞方法，会等待 [Server.Close] 执行完之后才返回。
// 始终返回非空的错误对象，如果是由 [Server.Close] 关闭的，将返回 [http.ErrServerClosed]。
// 开始服务时会通过 INFO 通道输出当前已注册的路由。
func (s *Server) Serve() (err error) {
	if !s.state.CompareAndSwap(int32(Stopped), int32(Running)) {
		panic("当前状态无法运行")
	}

	// 启动时显示所有已经注册的路由项
	info := s.Logs().INFO()
	info.Buffer(func(b *buffer.Buffer) {
		b.AppendString(Phrase("registered routes").LocaleString(s.Negotiation().LocalePrinter())).AppendBytes('\n')
		for router := range s.Routers().Routers() {
			b.AppendString(router.Name()).AppendBytes('\n')
			for pattern, methods := range router.Routes() {
				b.AppendString("\t[").AppendString(strings.Join(methods, ", ")).AppendString("] ").
					AppendString(pattern).AppendBytes('\n')
			}
		}
	})

	err = s.startup.Serve(s)

	// 已经退出服务，无论是否有错，都选关闭所有注册的 closes
	for _, f := range slices.Backward(s.closes) {
		if err := f(); err != nil { // 出错不退出，继续其它操作。
			s.Logs().ERROR().Error(err)
		}
	}

	// 如果是由 Close 触发的，还要等待其 Done 信号。
	if errors.Is(err, http.ErrServerClosed) {
		<-s.Done()
	} else {
		s.closeDone()
		s.setState(Failed) // 不是由 Close 关闭，表示出错了，使用 Failed
	}

	s.services.waitExit() // 这个要等待 done 才能触发

	s.Logs().Free() // 最后才释放日志对象
	return err
}

// Close 关闭服务
//
// 在执行完之后会通知 Serve 返回。
//
// 调用此方法表示 [Server] 的生命周期结束，对象将处于不可用状态。
func (s *Server) Close(shutdownTimeout time.Duration) {
	if !s.state.CompareAndSwap(int32(Running), int32(Cancelled)) {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)

	defer func() {
		cancel()
		s.closeDone()
	}()

	if err := s.startup.Close(ctx); err != nil {
		s.Logs().ERROR().Error(err)
	}
}

func (s *Server) closeDone() { s.cancel() }
