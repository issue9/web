// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import (
	"maps"
	"net/http"
	"time"

	"github.com/issue9/cache"
	"github.com/issue9/cache/drivers/memory"
	"github.com/issue9/config"
	"github.com/issue9/localeutil"
	"github.com/issue9/logs/v8"
	"github.com/issue9/logs/v8/handlers"
	"github.com/issue9/mux/v10/header"
	"github.com/issue9/unique/v2"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/negotiation/codecs"
	"github.com/issue9/web/selector"
	"github.com/issue9/web/server/registry"
)

const DefaultConfigDir = "@.config" // 默认的配置目录地址

const (
	typeHTTP int = iota
	typeGateway
	typeService
)

type Option func(*options)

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
// 如果此值为空则初始化一个空的日志系统，不会输出任何信息。
func WithLogs(l *logs.Logs) Option { return func(o *options) { o.logs = l } }

// WithStartup 指定服务的启动器
//
// 如果为空会使用 web.NewHTTPServerStartup(&http.Server{}) 作为默认值。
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
func WithNegotiation(n *web.Negotiation) Option { return func(o *options) { o.negotiation = n } }

// WithPlugin 指定对 [web.Server] 进行初始化的插件
//
// 这些插件会在 [web.Server.Serve] 运行之前被调用。
func WithPlugin(p ...web.Plugin) Option {
	return func(o *options) { o.plugins = append(o.plugins, p...) }
}

// WithRegistry 指定注册中心实例
//
// NOTE: 仅在 [NewService] 和 [NewGateway] 中才会有效果。
func WithRegistry(r registry.Registry) Option { return func(o *options) { o.registry = r } }

// WithPeer 指定微服务终端的地址
//
// NOTE: 仅在 [NewService] 中才会有效果。
func WithPeer(p selector.Peer) Option { return func(o *options) { o.peer = p } }

// WithMapper 指定微服务网关时的 URL 映射关系
//
// NOTE: 仅在 [NewGateway] 中才会有效果。
func WithMapper(m map[string]web.RouterMatcher) Option {
	return func(o *options) { maps.Copy(o.mapper, m) }
}

// options 初始化 [web.Server] 的参数
//
// NOTE: 这些参数都有默认值，且无法在 [web.Server] 初始化之后进行更改。
type options struct {
	location       *time.Location
	cache          cache.Driver
	logs           *logs.Logs
	startup        web.Startup
	idGenerator    func() string
	routersOptions []web.RouterOption
	requestIDKey   string
	negotiation    *web.Negotiation
	plugins        []web.Plugin
	registry       registry.Registry
	peer           selector.Peer
	mapper         map[string]web.RouterMatcher
}

func sanitizeOptions(t int, opt ...Option) (*options, error) {
	o := &options{mapper: make(map[string]web.RouterMatcher, 5)}
	for _, oo := range opt {
		oo(o)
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

	c, err := config.BuildDir(config.AllSerializers(), DefaultConfigDir)
	if err != nil {
		return nil, locales.NewFieldError("Config", err)
	}
	tag, err := localeutil.DetectUserLanguageTag()
	if err != nil {
		return nil, locales.NewFieldError("Negotiation", err)
	}

	if o.requestIDKey == "" {
		o.requestIDKey = header.XRequestID
	}

	if o.negotiation == nil {
		mt := negotiation.NewMediaType(codecs.NewJSON(), header.JSON, "application/problem+json", "", negotiation.PatchKindNone)
		o.negotiation = web.NewNegotiation(tag, c).AddMediaType(mt)
	}

	if o.logs == nil {
		o.logs = logs.New(handlers.NewNop(), logs.WithLocale(o.negotiation.LocalePrinter()))
	}

	switch t {
	case typeHTTP: // 不需要处理任何数据
	case typeGateway:
		if o.registry == nil {
			return o, locales.NewFieldError("Registry", locales.CanNotBeEmpty)
		}
		if len(o.mapper) == 0 {
			return o, locales.NewFieldError("Mapper", locales.CanNotBeEmpty)
		}
	case typeService:
		if o.registry == nil {
			return o, locales.NewFieldError("Registry", locales.CanNotBeEmpty)
		}
		if o.peer == nil {
			return o, locales.NewFieldError("Peer", locales.CanNotBeEmpty)
		}
	default:
		panic("参数 t 取值错误")
	}

	return o, nil
}

func (o *options) newServer(id, version string) *web.Server {
	srv := web.NewServer(id, version, o.startup, o.location, o.logs, o.idGenerator,
		o.cache, o.negotiation, o.requestIDKey, o.routersOptions...)

	for _, plugin := range o.plugins { // NOTE: 需要保证在最后
		plugin.Plugin(srv)
	}
	return srv
}
