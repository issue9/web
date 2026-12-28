// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package config

import (
	"crypto/tls"
	"net/http"
	"os"
	"time"

	"github.com/issue9/filter"
	"github.com/issue9/mux/v10/header"
	"golang.org/x/crypto/acme/autocert"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/server"
)

type (
	httpConfig struct {
		// 端口
		//
		// 格式与 [http.Server.Addr] 相同。可以为空，表示由 [http.Server] 确定其默认值。
		Port string `yaml:"port,omitempty" json:"port,omitempty" xml:"port,attr,omitempty" toml:"port,omitempty" huml:"port,omitempty" kdl:"port,omitempty"`

		// [web.Router.URL] 的默认前缀
		//
		// 如果是非标准端口，应该带上端口号。
		//
		// NOTE: 每个路由可使用 [web.WithURLDomain] 重新定义该值。
		URL string `yaml:"url,omitempty" json:"url,omitempty" xml:"url,omitempty" toml:"url,omitempty" huml:"url,omitempty" kdl:"url,omitempty"`

		// x-request-id 的报头名称
		//
		// 如果为空，则采用 [header.XRequestID] 作为默认值。
		RequestID string `yaml:"requestID,omitempty" json:"requestID,omitempty" xml:"requestID,omitempty" toml:"requestID,omitempty" huml:"requestID,omitempty" kdl:"requestID,omitempty"`

		// 网站的域名证书
		//
		// NOTE: 不能同时与 ACME 生效
		Certificates []*certificateConfig `yaml:"certificates,omitempty" json:"certificates,omitempty" xml:"certificates>certificate,omitempty" toml:"certificates,omitempty" huml:"certificates,omitempty" kdl:"certificates,omitempty"`

		// ACME 协议的证书
		//
		// NOTE: 不能同时与 Certificates 生效
		ACME *acmeConfig `yaml:"acme,omitempty" json:"acme,omitempty" xml:"acme,omitempty" toml:"acme,omitempty" huml:"acme,omitempty" kdl:"acme,omitempty"`

		tlsConfig *tls.Config

		// 自定义报头功能
		//
		// 报头会输出到包括 404 在内的所有请求返回。可以为空。
		//
		// NOTE: 如果是与 CORS 相关的定义，则可能在 CORS 字段的定义中被修改。
		//
		// NOTE: 报头内容可能会被后续的中间件修改。
		Headers []headerConfig `yaml:"headers,omitempty" json:"headers,omitempty" xml:"headers>header,omitempty" toml:"headers,omitempty" huml:"headers,omitempty" kdl:"header,multiple,omitempty"`

		// 自定义[跨域请求]设置项
		//
		// NOTE: 这些设置对所有路径均有效，但会被 [web.Routers.New] 的参数修改。
		//
		// [跨域请求]: https://developer.mozilla.org/zh-CN/docs/Web/HTTP/cors
		CORS *corsConfig `yaml:"cors,omitempty" json:"cors,omitempty" xml:"cors,omitempty" toml:"cors,omitempty" huml:"cors,omitempty" kdl:"cors,omitempty"`

		// Trace 是否启用 TRACE 请求
		//
		// 可通过 [RegisterTraceHandler] 注册 TRACE 处理函数。默认包含以下几个可选参数：
		//  - disable 禁用 TRACE 请求；
		//  - body 启用 TRACE，且在返回内容中包含了请求端的 body 内容；
		//  - nobody 启用 TRACE，但是在返回内容中不包含请求端的 body 内容；
		// 默认为 disable。
		//
		// NOTE: 这些设置对所有路径均有效，但会被 [web.Routers.New] 的参数修改。
		Trace        string `yaml:"trace,omitempty" json:"trace,omitempty" xml:"trace,omitempty" toml:"trace,omitempty" huml:"trace,omitempty" kdl:"trace,omitempty"`
		traceRO      web.RouterOption
		traceHandler web.HandlerFunc

		init       func([]server.Option) []server.Option
		httpServer *http.Server
	}

	headerConfig struct {
		// 报头名称
		Key string `yaml:"key" json:"key" xml:"key,attr" toml:"key" huml:"key" kdl:"key"`

		// 报头对应的值
		Value string `yaml:"value" json:"value" xml:",chardata" toml:"value" huml:"value" kdl:"value"`
	}

	certificateConfig struct {
		// 公钥文件地址
		Cert string `yaml:"cert,omitempty" json:"cert,omitempty" xml:"cert,omitempty" toml:"cert,omitempty" huml:"cert,omitempty" kdl:"cert,omitempty"`

		// 私钥文件地址
		Key string `yaml:"key,omitempty" json:"key,omitempty" xml:"key,omitempty" toml:"key,omitempty" huml:"key,omitempty" kdl:"key,omitempty"`
	}

	acmeConfig struct {
		// 申请的域名列表
		Domains []string `yaml:"domains" json:"domains" xml:"domain" toml:"domain" huml:"domain" kdl:"domain"`

		// acme 缓存目录
		Cache string `yaml:"cache" json:"cache" xml:"cache" toml:"cache" huml:"cache" kdl:"cache"`

		// 申请者邮箱
		Email string `yaml:"email,omitempty" json:"email,omitempty" xml:"email,omitempty" toml:"email,omitempty" huml:"email,omitempty" kdl:"email,omitempty"`

		// 定义提早几天开始续订，如果为 0 表示提早 30 天。
		RenewBefore uint `yaml:"renewBefore,omitempty" json:"renewBefore,omitempty" xml:"renewBefore,attr,omitempty" toml:"renewBefore,omitempty" huml:"renewBefore,omitempty" kdl:"renewBefore,omitempty"`
	}

	corsConfig struct {
		// 指定跨域中的 Access-Control-Allow-Origin 报头内容
		//
		// 如果为空，表示禁止跨域请示，如果包含了 *，表示允许所有。
		Origins []string `yaml:"origins,omitempty" json:"origins,omitempty" xml:"origins>origin,omitempty" toml:"origins,omitempty" huml:"origins,omitempty" kdl:"origins,omitempty"`

		// 表示 Access-Control-Allow-Headers 报头内容
		AllowHeaders []string `yaml:"allowHeaders,omitempty" json:"allowHeaders,omitempty" xml:"allowHeaders>header,omitempty" toml:"allowHeaders,omitempty" huml:"allowHeaders,omitempty" kdl:"allowHeaders,omitempty"`

		// 表示 Access-Control-Expose-Headers 报头内容
		ExposedHeaders []string `yaml:"exposedHeaders,omitempty" json:"exposedHeaders,omitempty" xml:"exposedHeaders>header,omitempty" toml:"exposedHeaders,omitempty" huml:"exposedHeaders,omitempty" kdl:"exposedHeaders,omitempty"`

		// 表示 Access-Control-Max-Age 报头内容
		//
		// 有以下几种取值：
		//   - 0 不输出该报头，默认值；
		//   - -1 表示禁用；
		//   - 其它 >= -1 的值正常输出数值；
		MaxAge int `yaml:"maxAge,omitempty" json:"maxAge,omitempty" xml:"maxAge,attr,omitempty" toml:"maxAge,omitempty" huml:"maxAge,omitempty" kdl:"maxAge,omitempty"`

		// 表示 Access-Control-Allow-Credentials 报头内容
		AllowCredentials bool `yaml:"allowCredentials,omitempty" json:"allowCredentials,omitempty" xml:"allowCredentials,attr,omitempty" toml:"allowCredentials,omitempty" huml:"allowCredentials,omitempty" kdl:"allowCredentials,omitempty"`
	}
)

func (conf *configOf[T]) buildHTTP(f *filter.Filter) {
	if conf.HTTP == nil {
		conf.HTTP = &httpConfig{}
	}

	if f.ApplyFilter("http", conf.HTTP.sanitize); f.HasError() {
		return
	}
	if conf.HTTP.init != nil {
		conf.init = append(conf.init, conf.HTTP.init)
	}
}

// fileExistsRule 检测路径是否为已存在的普通文件
func fileExistsRule(p string) bool {
	f, err := os.Stat(p)
	return err == nil && f.Mode().IsRegular()
}

// dirExistsRule 检测路径是否为已存在的目录
func dirExistsRule(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func (cert *certificateConfig) sanitize(f *filter.Filter) {
	f.Valid("cert", cert.Cert, fileExistsRule, locales.NotFound).
		Valid("key", cert.Key, fileExistsRule, locales.NotFound)
}

func (h *httpConfig) sanitize(f *filter.Filter) {
	if h.RequestID == "" {
		h.RequestID = header.XRequestID
	}

	if h.Trace == "" {
		h.Trace = "disable"
	}

	h.traceRO = web.WithTrace(h.Trace != "disable")

	var found bool
	if h.traceHandler, found = traceFactory.get(h.Trace); !found {
		f.AddReason("trace", locales.NotFound)
		return
	}

	f.ApplyFilter("", h.buildTLSConfig)
	if f.HasError() {
		return
	}

	h.buildInit()
	h.buildHTTPServer()
}

func (h *httpConfig) buildHTTPServer() {
	h.httpServer = &http.Server{
		Addr:      h.Port,
		TLSConfig: h.tlsConfig,
	}
}

func (h *httpConfig) buildInit() {
	h.init = func(o []server.Option) []server.Option {
		if len(h.Headers) > 0 {
			o = append(o, server.WithPlugin(web.PluginFunc(func(s *web.Server) {
				s.Routers().Use(web.MiddlewareFunc(func(next web.HandlerFunc, _, _, _ string) web.HandlerFunc {
					return func(ctx *web.Context) web.Responser {
						for _, hh := range h.Headers {
							ctx.Header().Add(hh.Key, hh.Value)
						}
						return next(ctx)
					}
				}))
			})))
		}

		if h.CORS != nil {
			c := h.CORS
			cors := web.WithCORS(c.Origins, c.AllowHeaders, c.ExposedHeaders, c.MaxAge, c.AllowCredentials)
			o = append(o, server.WithRoutersOptions(cors))
		}

		if h.traceRO != nil {
			o = append(o, server.WithRoutersOptions(h.traceRO))
		}

		if h.URL != "" {
			o = append(o, server.WithRoutersOptions(web.WithPathPrefix(h.URL)))
		}

		return o
	}
}

func (h *httpConfig) buildTLSConfig(f *filter.Filter) {
	if len(h.Certificates) > 0 && h.ACME != nil {
		f.AddReason("acme", web.Phrase("conflict with certificates"))
		return
	}

	if h.ACME != nil {
		f.ApplyFilter("acme", h.ACME.sanitize)
		if !f.HasError() {
			h.tlsConfig = h.ACME.tlsConfig()
		}
		return
	}

	tlsConfig := &tls.Config{Certificates: make([]tls.Certificate, 0, len(h.Certificates))}
	for _, certificate := range h.Certificates {
		f.ApplyFilter("certificates", certificate.sanitize)
		if f.HasError() {
			return
		}

		cert, err := tls.LoadX509KeyPair(certificate.Cert, certificate.Key)
		if err != nil {
			f.AddError("certificates", err)
			return
		}
		tlsConfig.Certificates = append(tlsConfig.Certificates, cert)
	}
	h.tlsConfig = tlsConfig
}

func (l *acmeConfig) tlsConfig() *tls.Config {
	return (&autocert.Manager{
		Cache:       autocert.DirCache(l.Cache),
		Prompt:      autocert.AcceptTOS,
		HostPolicy:  autocert.HostWhitelist(l.Domains...),
		RenewBefore: time.Duration(l.RenewBefore) * 24 * time.Hour,
		Email:       l.Email,
	}).TLSConfig()
}

func (l *acmeConfig) sanitize(f *filter.Filter) {
	f.Valid("cache", l.Cache, dirExistsRule, locales.NotFound).
		Valid("domains", l.Domains, func(domains []string) bool { return len(domains) > 0 }, locales.CanNotBeEmpty)
}
