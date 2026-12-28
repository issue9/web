// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"time"

	"github.com/issue9/cache"
	"github.com/issue9/cache/drivers/memory"
	"github.com/issue9/config"
	"github.com/issue9/localeutil"
	"github.com/issue9/logs/v8"
	"github.com/issue9/logs/v8/handlers"
	"github.com/issue9/mux/v10"
	"github.com/issue9/mux/v10/header"
	"github.com/issue9/unique/v2"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/negotiation/codecs"
)

const DefaultConfigDir = "@.config" // 默认的配置目录地址

type Option func(*options)

// BuildTraceHandler 生成 TRACE 请求的处理方法
//
// body TRACE 返回内容是否带上 body
func BuildTraceHandler(body bool) web.HandlerFunc {
	return func(ctx *web.Context) web.Responser {
		if err := mux.Trace(ctx, ctx.Request(), body); err != nil {
			ctx.Logs().ERROR().Error(err)
		}
		return nil
	}
}

// WithTrace 指定 TRACE 请求的处理方式
func WithTrace(t web.HandlerFunc) Option { return func(o *options) { o.trace = t } }

// WithVersion 指定版本号
//
// 如果未指定，则会尝试调用 [web.GetAppVersion] 获取一个默认值。
func WithVersion(v string) Option { return func(o *options) { o.version = v } }

// WithLocation 指定服务器时区
//
// 若未指定则使用 [time.Local]
func WithLocation(loc *time.Location) Option { return func(o *options) { o.location = loc } }

// WithCache 指定缓存系统
//
// 若未指定则采用 [github.com/issue9/cache/drivers/memory.New] 作为默认值。
func WithCache(c cache.Driver) Option { return func(o *options) { o.cache = c } }

// WithLogs 指定日志系统
//
// 如果未指定则初始化一个空的日志系统，不会输出任何信息。
//
// 创建的日志对象会由 Server 统一关闭。
func WithLogs(h logs.Handler, opt ...logs.Option) Option {
	if h == nil {
		panic("参数 h 不能为 nil")
	}
	return func(o *options) { o.logs = logs.New(h, opt...) }
}

// WithStartup 指定服务的启动器
//
// 如果为空会使用 `web.NewHTTPServerStartup(&http.Server{})` 作为默认值。
func WithStartup(s web.Startup) Option { return func(o *options) { o.startup = s } }

// WithIDGenerator 指定生成唯一字符串的方法
//
// 供 [server.Server.UniqueID] 使用。
//
// 如果为空，将采用 [unique.NewString] 作为生成方法。
//
// NOTE: 该值的修改，可能造成项目中的唯一 ID 不再唯一。
func WithIDGenerator(f func() string) Option { return func(o *options) { o.idGenerator = f } }

// WithRequestIDKey 指定获取 x-request-id 内容的报头名
//
// 如果为空，则采用 [header.XRequestID] 作为默认值
func WithRequestIDKey(key string) Option { return func(o *options) { o.requestIDKey = key } }

// WithRoutersOptions 指定路由选项
//
// 不要指定 [mux.WithRecovery] 选项，会被覆盖。
func WithRoutersOptions(ro ...web.RouterOption) Option {
	return func(o *options) { o.routersOptions = append(o.routersOptions, ro...) }
}

// WithNegotiation 指定编码方式
//
// 如果为空，则仅支持 JSON 编码，不支持压缩方式。
//
// NOTE: [web.Negotiation.Config] 需要用户自行关闭。
func WithNegotiation(n *web.Negotiation) Option { return func(o *options) { o.negotiation = n } }

// WithPlugin 指定对 [web.Server] 进行初始化的插件
//
// 这些插件会在 [web.Server.Serve] 运行之前被调用。
func WithPlugin(p ...web.Plugin) Option {
	return func(o *options) { o.plugins = append(o.plugins, p...) }
}

type options struct {
	trace          web.HandlerFunc
	version        string
	location       *time.Location
	cache          cache.Driver
	logs           *logs.Logs
	startup        web.Startup
	idGenerator    func() string
	routersOptions []web.RouterOption
	requestIDKey   string
	negotiation    *web.Negotiation
	plugins        []web.Plugin
}

func sanitizeOptions(opt ...Option) (*options, error) {
	o := &options{}
	for _, oo := range opt {
		oo(o)
	}

	if o.version == "" {
		o.version = web.GetAppVersion("")
	}

	if o.location == nil {
		o.location = time.Local
	}

	if o.startup == nil {
		o.startup = web.NewHTTPServerStartup(&http.Server{})
	}

	if o.idGenerator == nil {
		u := unique.NewString(1000)
		o.idGenerator = u.String
		o.plugins = append(o.plugins, web.PluginFunc(func(srv *web.Server) {
			srv.Services().Add(locales.UniqueIdentityGenerator, u.Serve)
		}))
	}

	if o.cache == nil {
		o.cache = memory.New()
	}

	if o.requestIDKey == "" {
		o.requestIDKey = header.XRequestID
	}

	if o.negotiation == nil {
		c, err := config.BuildDir(config.AllSerializers(), DefaultConfigDir)
		if err != nil {
			return nil, locales.NewFieldError("Config", err)
		}

		tag, err := localeutil.DetectUserLanguageTag()
		if err != nil {
			return nil, locales.NewFieldError("Negotiation", err)
		}

		mt := codecs.NewMediaType(codecs.NewJSON[*web.Context](), header.JSON, "application/problem+json", "", negotiation.PatchKindNone)

		o.negotiation = web.NewNegotiation(tag, c).AddMediaType(mt)
	}

	if o.logs == nil {
		o.logs = logs.New(handlers.NewNop(), logs.WithLocale(o.negotiation.LocalePrinter()))
	}

	return o, nil
}

func (o *options) newServer(id string) *web.Server {
	srv := web.NewServer(id, o.version, o.startup, o.location, o.logs, o.idGenerator,
		o.cache, o.negotiation, o.requestIDKey, o.trace, o.routersOptions...)

	for _, plugin := range o.plugins { // NOTE: 需要保证在最后
		plugin.Plugin(srv)
	}
	return srv
}
