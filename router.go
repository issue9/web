// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"iter"
	"net/http"

	"github.com/issue9/mux/v10"
	"github.com/issue9/mux/v10/header"
	"github.com/issue9/mux/v10/types"
	"github.com/issue9/source"

	"github.com/issue9/web/problems"
)

type (
	Router            = mux.Router[HandlerFunc]
	Prefix            = mux.Prefix[HandlerFunc]
	Resource          = mux.Resource[HandlerFunc]
	RouterMatcher     = mux.Matcher
	RouterMatcherFunc = mux.MatcherFunc
	RouterOption      = mux.Option
	MiddlewareFunc    = types.MiddlewareFunc[HandlerFunc]
	Middleware        = types.Middleware[HandlerFunc]

	// HandlerFunc 路由的处理函数原型
	//
	// 向客户端输出内容的有两种方法，一种是通过 [Context.Write] 方法；
	// 或是返回 [Responser] 对象。前者在调用 [Context.Write] 时即输出内容，
	// 后者会在整个请求退出时才将 [Responser] 进行编码输出。
	//
	// 返回值可以为空，表示在中间件执行过程中已经向客户端输出同内容。
	HandlerFunc func(*Context) Responser

	// Routers 提供管理路由的接口
	Routers struct {
		g *mux.Group[HandlerFunc]
	}
)

func notFound(ctx *Context) Responser { return ctx.NotFound() }

func trace(ctx *Context) Responser {
	if err := mux.Trace(ctx, ctx.Request(), false); err != nil {
		ctx.Logs().ERROR().Error(err)
	}
	return nil
}

func buildNodeHandle(status int) types.BuildNodeHandler[HandlerFunc] {
	return func(n types.Node) HandlerFunc {
		return func(ctx *Context) Responser {
			ctx.Header().Set(header.Allow, n.AllowHeader())

			if ctx.Request().Method == http.MethodOptions { // OPTIONS 200
				return ResponserFunc(func(ctx *Context) {
					nego := ctx.Server().Negotiation()

					ctx.Header().Set(header.AcceptEncoding, nego.AcceptEncodingHeader())
					ctx.Header().Set(header.Accept, nego.AcceptHeader())
					ctx.Header().Set(header.AcceptLanguage, nego.AcceptLanguageHeader())
					if nego.AcceptPatchHeader() != "" {
						ctx.Header().Set(header.AcceptPatch, nego.AcceptPatchHeader())
					}
					if nego.AcceptQueryHeader() != "" {
						ctx.Header().Set("Accept-Query", nego.AcceptQueryHeader())
					}

					ctx.WriteHeader(http.StatusOK)
				})
			}
			pid, _ := problems.FromStatus(status) // ctx.Problem 中会处理找不到 status 的情况
			return ctx.Problem(pid)
		}
	}
}

func (s *Server) call(w http.ResponseWriter, r *http.Request, route *types.Route, f HandlerFunc) {
	if ctx := s.NewContext(w, r, route); ctx != nil {
		defer ctx.freeContext()
		if resp := f(ctx); resp != nil {
			resp.Apply(ctx)
		}
	}
}

// Routers 路由管理
func (s *Server) Routers() *Routers { return s.routers }

// Get 获取指定名称的路由
//
// name 指由 [Routers.New] 的 name 参数指定的值；
func (r *Routers) Get(name string) *Router { return r.g.Router(name) }

// New 声明新路由
func (r *Routers) New(name string, matcher RouterMatcher, o ...RouterOption) *Router {
	return r.g.New(name, matcher, o...)
}

// Remove 删除指定名称的路由
//
// name 指由 [Routers.New] 的 name 参数指定的值；
func (r *Routers) Remove(name string) { r.g.Remove(name) }

// Routers 返回所有的路由
func (r *Routers) Routers() iter.Seq[*Router] { return r.g.Routers() }

// Use 对所有的路由使用中间件
func (r *Routers) Use(m ...Middleware) { r.g.Use(m...) }

// 相对于 [mux.WithRecovery]，当前方法提供了对 [problems.NewError] 错误的处理。
func withRecovery(s *Server) RouterOption {
	return mux.WithRecovery(func(w http.ResponseWriter, msg any) {
		status := http.StatusInternalServerError
		err, isErr := msg.(error)
		if isErr {
			if pe, ok := errors.AsType[*problems.Error](err); ok {
				status = s.Problems().Get(pe.ID()).Status
			}
		}

		http.Error(w, http.StatusText(status), status)
		s.Logs().ERROR().String(source.Stack(4, true, msg))
	})
}

// WithCORS 自定义跨域请求设置项
//
// 具体参数可参考 [mux.WithCORS]。
func WithCORS(origin, allowHeaders, exposedHeaders []string, maxAge int, allowCredentials bool) RouterOption {
	return mux.WithCORS(origin, allowHeaders, exposedHeaders, maxAge, allowCredentials)
}

// WithDenyCORS 禁用跨域请求
func WithDenyCORS() RouterOption { return mux.WithDenyCORS() }

// WithAllowedCORS 允许跨域请求
func WithAllowedCORS(maxAge int) RouterOption { return mux.WithAllowedCORS(maxAge) }

// WithPathPrefix 为 [Router.URL] 生成的地址带上域名
func WithPathPrefix(prefix string) RouterOption { return mux.WithPathPrefix(prefix) }

// WithTrace 控制 TRACE 请求是否有效
func WithTrace(v bool) RouterOption { return mux.WithTrace(v) }

func WithAnyInterceptor(rule string) RouterOption { return mux.WithAnyInterceptor(rule) }

func WithDigitInterceptor(rule string) RouterOption { return mux.WithDigitInterceptor(rule) }

func WithWordInterceptor(rule string) RouterOption { return mux.WithWordInterceptor(rule) }

func WithInterceptor(f types.InterceptorFunc, rule ...string) RouterOption {
	return mux.WithInterceptor(f, rule...)
}

func WithCleanPath(v bool) RouterOption { return mux.WithCleanPath(v) }

func WithCaseInsensitive(v bool) RouterOption { return mux.WithCaseInsensitive(v) }

func WithHandleError(h mux.HandleErrorFunc) RouterOption { return mux.WithHandleError(h) }
