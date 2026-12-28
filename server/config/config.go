// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

//go:generate gsd -lang=zh-CN -dir=./ -o=./README.md -tags=json,xml,yaml,toml,huml,kdl -object=configOf -title=配置对象 "-desc=包含从配置文件初始化 Server 对象需要的所有配置项"

// Package config 从配置文件初始化 [web.Server]
//
// NOTE: 部分配置项在实际运行之后再修改，可能导致程序出错，比如唯一 ID 的生成器，
// 修改之后可能导致与之前的 ID 重复等问题。
package config

import (
	"io/fs"
	"log"
	"reflect"
	"runtime/debug"
	"time"

	"github.com/issue9/cache"
	"github.com/issue9/config"
	"github.com/issue9/filter"
	"github.com/issue9/localeutil"
	"github.com/issue9/mux/v10"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/message/catalog"

	"github.com/issue9/web"
	"github.com/issue9/web/internal/locale"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/selector"
	"github.com/issue9/web/server"
	"github.com/issue9/web/server/registry"
)

type ConfigFilter interface {
	FilterConfig(*filter.Filter)
}

// 在项目正式运行之后，对于配置项的修改应该慎之又慎，
// 不当的修改可能导致项目运行过程中出错，比如改变了唯一 ID
// 的生成规则，可能会导致新生成的唯一 ID 与之前的 ID 重复。
type configOf[T comparable] struct {
	XMLName struct{} `yaml:"-" json:"-" toml:"-" xml:"web" huml:"-" kdl:"-"`

	syntaxOnly bool // 仅做语法校验，不执行有副作用的对象构建

	dir string

	// 内存限制
	//
	// 如果小于等于 0，表示不设置该值。
	// 具体功能可参考[文档]。除非对该功能非常了解，否则不建议设置该值。
	//
	// [文档]: https://pkg.go.dev/runtime/debug#SetMemoryLimit
	MemoryLimit int64 `yaml:"memoryLimit,omitempty" json:"memoryLimit,omitempty" xml:"memoryLimit,attr,omitempty" toml:"memoryLimit,omitempty" huml:"memoryLimit,omitempty" kdl:"memoryLimit,omitempty"`

	// 日志系统的配置项
	//
	// 如果为空，所有日志输出都将被抛弃。
	Logs *logsConfig `yaml:"logs,omitempty" xml:"logs,omitempty" json:"logs,omitempty" toml:"logs,omitempty" huml:"logs,omitempty" kdl:"logs,omitempty"`

	// 指定默认语言
	//
	// 服务端的默认语言以及客户端未指定 accept-language 时的默认值。
	// 如果为空，则会尝试当前用户的语言。
	Language    string `yaml:"language,omitempty" json:"language,omitempty" xml:"language,attr,omitempty" toml:"language,omitempty" huml:"language,omitempty" kdl:"language,omitempty"`
	languageTag language.Tag

	// 与 HTTP 请求相关的设置项
	HTTP *httpConfig `yaml:"http,omitempty" json:"http,omitempty" xml:"http,omitempty" toml:"http,omitempty" huml:"http,omitempty" kdl:"http,omitempty"`

	// 时区名称
	//
	// 可以是 Asia/Shanghai 等，具体可参考[文档]。
	//
	// 为空和 Local(注意大小写) 值都会被初始化本地时间。
	//
	// [文档]: https://en.wikipedia.org/wiki/List_of_tz_database_time_zones
	Timezone string `yaml:"timezone,omitempty" json:"timezone,omitempty" xml:"timezone,omitempty" toml:"timezone,omitempty" huml:"timezone,omitempty" kdl:"timezone,omitempty"`
	location *time.Location

	// 指定缓存对象
	//
	// 如果为空，则会采用内存作为缓存对象。
	Cache *cacheConfig `yaml:"cache,omitempty" json:"cache,omitempty" xml:"cache,omitempty" toml:"cache,omitempty" huml:"cache,omitempty" kdl:"cache,omitempty"`
	cache cache.Driver

	// 指定配置文件的序列化
	//
	// 可通过 [RegisterFileSerializer] 进行添加额外的序列化方法。默认为空，可以有以下可选值：
	//  - yaml 支持 .yaml 和 .yml 两种后缀名的文件
	//  - xml 支持 .xml 后缀名的文件
	//  - json 支持 .json 后缀名的文件
	//  - toml 支持 .toml 后缀名的文件
	//  - jsonc 支持 .jsonc 后缀名的文件
	//  - hjson 支持 .hjson 后缀名的文件
	//  - huml 支持 .huml 后缀名的文件
	//  - kdl 支持 .kdl 后缀名的文件
	//
	// 如果为空，表示支持以上所有格式。
	FileSerializers []string `yaml:"fileSerializers,omitempty" json:"fileSerializers,omitempty" xml:"fileSerializers>fileSerializer,omitempty" toml:"fileSerializers,omitempty" huml:"fileSerializers,omitempty" kdl:"fileSerializers,omitempty"`
	config          *config.Config

	// 压缩的相关配置
	//
	// 如果为空，那么不支持压缩功能。
	Compressors []*compressConfig `yaml:"compressions,omitempty" json:"compressions,omitempty" xml:"compressions>compression,omitempty" toml:"compressions,omitempty" huml:"compressions,omitempty" kdl:"compressions,omitempty"`

	// 指定可用的 mediaTypes
	//
	// 如果为空，那么将不支持任何格式的内容输出。
	MediaTypes []*mediaTypeConfig `yaml:"mediaTypes,omitempty" json:"mediaTypes,omitempty" xml:"mediaTypes>mediaType,omitempty" toml:"mediaTypes,omitempty" huml:"mediaTypes,omitempty" kdl:"mediaType,multiple,omitempty"`

	negotiation *web.Negotiation

	// 唯一 ID 生成器
	//
	// 该值由 [RegisterIDGenerator] 注册而来，默认情况下，有以下三个选项：
	//  - date 日期格式，默认值；
	//  - string 普通的字符串；
	//  - number 数值格式；
	//
	// NOTE: 一旦运行在生产环境，就不应该修改此属性，除非能确保新的函数生成的 ID 不与之前生成的 ID 重复。
	IDGenerator string `yaml:"idGenerator,omitempty" json:"idGenerator,omitempty" xml:"idGenerator,omitempty" toml:"idGenerator,omitempty" huml:"idGenerator,omitempty" kdl:"idGenerator,omitempty"`
	idGenerator func() string

	// 指定服务发现和注册中心
	//
	// NOTE: 作为微服务和网关时才会有效果
	Registry *registryConfig `yaml:"registry,omitempty" json:"registry,omitempty" xml:"registry,omitempty" toml:"registry,omitempty" huml:"registry,omitempty" kdl:"registry,omitempty"`

	// 作为微服务时的节点地址
	//
	// NOTE: 作为微服务时才会有效果
	Peer string `yaml:"peer,omitempty" json:"peer,omitempty" xml:"peer,omitempty" toml:"peer,omitempty" huml:"peer,omitempty" kdl:"peer,omitempty"`
	peer selector.Peer

	// 作为微服务网关时的外部请求映射方式
	//
	// NOTE: 作为微服务的网关时才会有效果
	Mappers []*mapperConfig `yaml:"mappers,omitempty" json:"mappers,omitempty" xml:"mappers>mapper,omitempty" toml:"mappers,omitempty" huml:"mappers,omitempty" kdl:"mappers,omitempty"`
	mapper  map[string]mux.Matcher

	// 用户自定义的配置项
	//
	// 如果 T 实现了 [ConfigFilter]，那么会调用该类型的方法对数据进行验证。
	User T `yaml:"user,omitempty" json:"user,omitempty" xml:"user,omitempty" toml:"user,omitempty" huml:"user,omitempty" kdl:"user,omitempty"`

	// 由其它选项生成的初始化方法
	init []func([]server.Option) []server.Option
}

func load[T comparable](configDir, filename string) (
	opts []server.Option, mapper map[string]mux.Matcher, peer selector.Peer, registry registry.Registry, user T, err error,
) {
	if filename == "" {
		tag, err := localeutil.DetectUserLanguageTag()
		if err != nil {
			return nil, nil, nil, nil, user, web.NewStackError(err)
		}

		conf, err := config.Dir(nil, configDir)
		if err != nil {
			return nil, nil, nil, nil, user, web.NewStackError(err)
		}

		opts = []server.Option{
			server.WithNegotiation(web.NewNegotiation(tag, conf)),
			server.WithPlugin(web.PluginFunc(func(s *web.Server) { s.OnClose(conf.Close) })),
		}
	} else {
		conf, err := loadConfig[T](configDir, filename, false)
		if err != nil {
			return nil, nil, nil, nil, user, web.NewStackError(err)
		}

		opts = []server.Option{
			server.WithPlugin(web.PluginFunc(func(s *web.Server) { s.OnClose(conf.close) })), // 放在第一个
			server.WithLocation(conf.location),
			server.WithCache(conf.cache),
			server.WithStartup(web.NewHTTPServerStartup(conf.HTTP.httpServer)),
			server.WithLogs(conf.Logs.handler, conf.Logs.options...),
			server.WithIDGenerator(conf.idGenerator),
			server.WithRequestIDKey(conf.HTTP.RequestID),
			server.WithNegotiation(conf.negotiation),
			server.WithTrace(conf.HTTP.traceHandler),
		}

		for _, i := range conf.init {
			opts = i(opts)
		}

		user = conf.User
		mapper = conf.mapper
		peer = conf.peer
		if conf.Registry != nil {
			registry = conf.Registry.registry
		}
	}

	return opts, mapper, peer, registry, user, nil
}

// LoadHTTP 从配置文件初始化 HTTP 服务对象
//
// configDir 项目配置文件所在的目录。
// 有以下几种前缀用于指定不同的保存目录：
//   - ~ 表示系统提供的配置文件目录，比如 Linux 的 XDG_CONFIG、Windows 的 AppData 等；
//   - @ 表示当前程序的主目录；
//   - ^ 表示绝对路径；
//   - # 表示工作路径；
//   - 其它则是直接采用 [config.Dir] 初始化。
//
// filename 用于指定项目的配置文件，相对于 configDir 文件系统。
// 如果此值为空，将返回 &Options{Config: config.Dir(nil, configDir)}。
// 文件的序列化方法由 [RegisterFileSerializer] 注册的列表中根据 filename 的扩展名进行查找。
//
// T 表示用户自定义的数据项，该数据来自配置文件中的 user 字段。
// 如果实现了 [ConfigFilter] 接口，则在加载后调用该接口；
//
// # 配置文件
//
// 对于配置文件各个字段的定义，可参考当前目录下的 [README.md]。
// 配置文件中除了固定的字段之外，还提供了泛型变量 User 用于指定用户自定义的额外字段。
//
// # 注册函数
//
// 当前包提供大量的注册函数，以用将某些无法直接采用序列化的内容转换可序列化的。
// 比如通过 [RegisterCompressor] 将 `gzip-default` 等字符串表示成压缩算法，
// 以便在配置文件进行指定。
//
// 所有的注册函数处理逻辑上都相似，碰上同名的会覆盖，否则是添加。
// 且默认情况下都提供了一些可选项，只有在用户需要额外添加自己的内容时才需要调用注册函数。
func LoadHTTP[T comparable](configDir, filename, id, version string) (*web.Server, T, error) {
	opts, _, _, _, user, err := load[T](configDir, filename)
	if err != nil {
		return nil, user, err
	}
	opts = append(opts, server.WithVersion(version))

	s, err := server.NewHTTP(id, opts...)
	if err != nil {
		return nil, user, err
	}
	return s, user, nil
}

// LoadService 从配置文件初始化微服务对象
//
// 参数说明可参考 [LoadHTTP]。
func LoadService[T comparable](configDir, filename, id, version string) (*web.Server, T, error) {
	opts, _, peer, registry, user, err := load[T](configDir, filename)
	if err != nil {
		return nil, user, err
	}
	opts = append(opts, server.WithVersion(version))

	s, err := server.NewService(id, registry, peer, opts...)
	if err != nil {
		return nil, user, err
	}
	return s, user, nil
}

// LoadGateway 从配置文件初始化网关务对象
//
// 参数说明可参考 [LoadHTTP]。
func LoadGateway[T comparable](configDir, filename, id, version string) (*web.Server, T, error) {
	opts, mapper, _, registry, user, err := load[T](configDir, filename)
	if err != nil {
		return nil, user, err
	}
	opts = append(opts, server.WithVersion(version))

	s, err := server.NewGateway(id, registry, mapper, opts...)
	if err != nil {
		return nil, user, err
	}
	return s, user, nil
}

func (conf *configOf[T]) filter() filter.Map {
	if conf.MemoryLimit > 0 {
		conf.init = append(conf.init, func(opts []server.Option) []server.Option {
			debug.SetMemoryLimit(conf.MemoryLimit)
			return opts
		})
	}

	e, c := filter.CreateMapCollector()

	f := filter.New("o", !conf.syntaxOnly, c) // 语法检测模式（syntaxOnly）纯校验无副作用，收集全部错误以便一次报全。

	f.Apply("language", &conf.languageTag, func(value *language.Tag) web.LocaleStringer {
		if conf.Language == "" {
			conf.Language = localeutil.DetectUserLanguage()
		}

		tag, err := language.Parse(conf.Language)
		if err != nil {
			return web.Phrase(err.Error())
		}

		*value = tag
		return nil
	}).ApplyFilter("cache", conf.buildCache).
		ApplyFilter("", conf.buildLogs).
		ApplyFilter("", conf.buildTimezone).
		ApplyFilter("", conf.buildHTTP).
		ApplyFilter("", conf.buildNegotiation).
		ApplyFilter("", conf.buildConfig).
		ApplyFilter("", conf.buildMicro).
		ApplyFilter("", conf.buildIDGen)

	// 即使用户配置恰好为零值也应执行 ConfigFilter，仅当为 nil 指针时跳过，避免对 nil 接收者调用 FilterConfig。
	if s, ok := (any)(conf.User).(ConfigFilter); ok && !isNilPointer(s) {
		f.ApplyFilter("user", s.FilterConfig)
	}

	if f.HasError() {
		return e
	}
	return nil
}

func isNilPointer(v any) bool {
	rv := reflect.ValueOf(v)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}

func (conf *configOf[T]) buildIDGen(f *filter.Filter) {
	if conf.IDGenerator == "" {
		conf.IDGenerator = "date"
	}
	g, found := idGeneratorFactory.get(conf.IDGenerator)
	if !found {
		f.AddReason("idGenerator", locales.NotFound)
		return
	}

	gen, srv := g()
	conf.idGenerator = gen
	if srv != nil {
		conf.init = append(conf.init, func(o []server.Option) []server.Option {
			return append(o, server.WithPlugin(web.PluginFunc(func(s *web.Server) {
				s.Services().Add(locales.UniqueIdentityGenerator, srv)
			})))
		})
	}
}

func (conf *configOf[T]) buildTimezone(f *filter.Filter) {
	if conf.Timezone == "" {
		conf.location = time.Local
	} else if loc, err := time.LoadLocation(conf.Timezone); err != nil {
		f.AddError("timezone", err)
	} else {
		conf.location = loc
	}
}

// CheckConfigSyntax 检测配置项语法是否正确
//
// 此函数以只校验模式运行，不会创建日志文件、目录或打开系统日志等有副作用的操作。
func CheckConfigSyntax(configDir, filename string) error {
	conf, err := loadConfig[any](configDir, filename, true)
	if conf != nil {
		return conf.close()
	}
	return err
}

// NewPrinter 根据参数指定的配置文件构建一个本地化的打印对象
//
// 语言由 [localeutil.DetectUserLanguageTag] 决定。
// fsys 指定了加载本地化文件的文件系统，glob 则指定了加载的文件匹配规则；
// 对于文件的序列化方式则是根据后缀名从由 [RegisterFileSerializer] 注册的项中查找。
func NewPrinter(glob string, fsys ...fs.FS) (*localeutil.Printer, error) {
	tag, err := localeutil.DetectUserLanguageTag()
	if err != nil {
		log.Println(err) // 输出错误，但是不中断执行
	}

	b := catalog.NewBuilder(catalog.Fallback(tag))
	if err := locale.Load(buildSerializerFromFactory(), b, glob, fsys...); err != nil {
		return nil, err
	}

	tag, _, _ = b.Matcher().Match(tag) // 从 b 中查找最合适的 tag
	return message.NewPrinter(tag, message.Catalog(b)), nil
}
