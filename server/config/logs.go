// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package config

import (
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/issue9/filter"
	"github.com/issue9/logs/v8"
	"github.com/issue9/logs/v8/handlers"
	"github.com/issue9/logs/v8/handlers/system"
	"github.com/issue9/logs/v8/writers"
	"github.com/issue9/term/v3/colors"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/server"
)

// LogsHandlerBuilder 构建 [logs.Handler] 的方法
type LogsHandlerBuilder = func(args []string, f *filter.Filter) (h logs.Handler, close func() error)

type LogsErrHandlerBuilder = func() logs.ErrorHandler

type logsConfig struct {
	// 是否在日志中显示调用位置
	Location bool `xml:"location,attr,omitempty" json:"location,omitempty" yaml:"location,omitempty" toml:"location,omitempty" huml:"location,omitempty" kdl:"location,omitempty"`

	// 日志显示的时间格式
	Created bool `xml:"created,attr,omitempty" json:"created,omitempty" yaml:"created,omitempty" toml:"created,omitempty" huml:"created,omitempty" kdl:"created,omitempty"`

	// 指定日志出错时的处理方法
	//
	// 可通过 [RegisterLogsErrorHandler] 方法注册，默认包含以下几个：
	//  - stderr 将错误信息输出到控制台 stderr；
	ErrHandler string `xml:"errHandler,attr,omitempty" json:"errHandler,omitempty" yaml:"errHandler,omitempty" toml:"errHandler,omitempty" huml:"errHandler,omitempty" kdl:"errHandler,omitempty"`

	// 允许开启的通道
	//
	// 为空表示采用 [logs.AllLevels]
	Levels []logs.Level `xml:"levels>level,omitempty" json:"levels,omitempty" yaml:"levels,omitempty" toml:"levels,omitempty" huml:"levels,omitempty" kdl:"levels,omitempty"`

	// 是否接管标准库的日志
	Std bool `xml:"std,attr,omitempty" json:"std,omitempty" yaml:"std,omitempty" toml:"std,omitempty" huml:"std,omitempty" kdl:"std,omitempty"`

	// 是否显示错误日志的调用堆栈
	StackError bool `xml:"stackError,attr,omitempty" json:"stackError,omitempty" yaml:"stackError,omitempty" toml:"stackError,omitempty" huml:"stackError,omitempty" kdl:"stackError,omitempty"`

	// 日志输出对象的配置
	//
	// 为空表示 [handlers.NewNop] 返回的对象。
	Handlers []*logHandlerConfig `xml:"handlers>handler" json:"handlers" yaml:"handlers" toml:"handlers" huml:"handlers" kdl:"handlers"`

	handler logs.Handler
	options []logs.Option
	cleanup []func() error
}

type logHandlerConfig struct {
	// NOTE: 时间格式定义在 Args 之中，而不是作为字段在当前对象之中。
	// 一般情况下终端里，时间格式只需要显示简短的以秒作为最大单位的即可，
	// 但是在文件日志里，可能还需要带上日期时间才方便。

	// 当前 Handler 支持的通道
	//
	// 为空表示采用 [logsConfig.Levels] 的值。
	Levels []logs.Level `xml:"level,omitempty" yaml:"levels,omitempty" json:"levels,omitempty" toml:"levels,omitempty" huml:"levels,omitempty" kdl:"levels,omitempty"`

	// Handler 的类型
	//
	// 可通过 [RegisterLogsHandler] 方法注册，默认包含了以下几个：
	//  - file 输出至文件；
	//  - smtp 邮件发送的日志；
	//  - term 输出至终端；
	//  - system 写入系统日志，该值暂时不支持 macOS 和 plan9，在这两个系统下请勿配置此项，否则可能 panic。
	Type string `xml:"type,attr" yaml:"type" json:"type" toml:"type" huml:"type" kdl:"type"`

	// 当前日志的初始化参数
	//
	// 根据以上的 type 不同而不同：
	//
	// # file:
	//
	//  0: 保存目录；
	//  1: 文件名的前缀部分；
	//  2： 文件的扩展名部分，可以不包含点；
	//  3: 文件的最大尺寸，单位 byte；
	//  4: 文件的格式，默认为 text，还可选为 json；
	//
	// # smtp:
	//
	//  0: 账号；
	//  1: 密码；
	//  2: 主题；
	//  3: 为 smtp 的主机地址，需要带上端口号；
	//  4: 接收邮件列表；
	//  5: 文件的格式，默认为 text，还可选为 json；
	//
	// # term
	//
	//  0: 输出的终端，可以是 stdout 或 stderr；
	//  1-7: Level 以及对应的字符颜色，格式：erro:blue，可用颜色：
	//   - default 默认；
	//   - black 黑；
	//   - red 红；
	//   - green 绿；
	//   - yellow 黄；
	//   - blue 蓝；
	//   - magenta 洋红；
	//   - cyan 青；
	//   - white 白；
	//
	// # system
	//
	//  没有参数
	Args []string `xml:"args>arg,omitempty" yaml:"args,omitempty" json:"args,omitempty" toml:"args,omitempty" huml:"args,omitempty" kdl:"args,omitempty"`
}

func (conf *configOf[T]) buildLogs(f *filter.Filter) {
	if conf.Logs == nil {
		conf.Logs = &logsConfig{}
	}

	if conf.syntaxOnly {
		f.ApplyFilter("", conf.Logs.checkSyntax)
		return
	}

	if f.ApplyFilter("", conf.Logs.build); f.HasError() {
		return
	}

	conf.init = append(conf.init, func(o []server.Option) []server.Option {
		return append(o, server.WithPlugin(web.PluginFunc(func(s *web.Server) { s.OnClose(conf.Logs.cleanup...) })))
	})
}

// checkSyntax 仅校验日志配置，不创建日志文件、目录或系统日志连接等有副作用的对象。
func (conf *logsConfig) checkSyntax(f *filter.Filter) {
	if conf.ErrHandler != "" {
		if _, found := logErrHandlerFactory.get(conf.ErrHandler); !found {
			f.AddReason("errHandler", locales.NotFound)
		}
	}

	for i, w := range conf.Handlers {
		field := "logs.handlers[" + strconv.Itoa(i) + "]"
		if _, found := logHandlersFactory.get(w.Type); !found {
			f.AddReason(field+".type", locales.NotFound)
			continue
		}
		// 自定义 handler 的校验逻辑耦合在构造函数中，语法校验模式不调用构造函数。
		if validate, found := logsHandlerValidators[w.Type]; found {
			f.ApplyFilter(field, func(ff *filter.Filter) {
				validate(w.Args, ff)
			})
		}
	}
}

func (conf *logsConfig) build(f *filter.Filter) {
	defer func() {
		if conf.handler == nil {
			conf.handler = handlers.NewNop()
		}
	}()

	if len(conf.Levels) == 0 { // 确保 buildHandler() 从 conf.Levels 继承的数据不是空的
		conf.Levels = logs.AllLevels()
	}

	o := make([]logs.Option, 0, 5)
	if conf.Location {
		o = append(o, logs.WithLocation(true))
	}
	if conf.Created {
		o = append(o, logs.WithCreated(true))
	}
	if conf.StackError {
		o = append(o, logs.WithDetail(true))
	}
	if conf.Std {
		o = append(o, logs.WithStd(true))
	}
	if len(conf.Levels) > 0 {
		o = append(o, logs.WithLevels(conf.Levels...))
	}

	if conf.ErrHandler != "" {
		if eh, found := logErrHandlerFactory.get(conf.ErrHandler); !found {
			f.AddReason("errHandler", locales.NotFound)
		} else {
			o = append(o, logs.WithErrorHandler(eh()))
		}
	}

	h, c := conf.buildHandler(f)
	if f.HasError() {
		return
	}

	conf.handler = h
	conf.options = o
	conf.cleanup = c
}

func (conf *logsConfig) buildHandler(f *filter.Filter) (logs.Handler, []func() error) {
	if len(conf.Handlers) == 0 {
		return handlers.NewNop(), nil
	}

	cleanup := make([]func() error, 0, 10)
	m := make(map[logs.Level][]logs.Handler, 6)
	for i, w := range conf.Handlers {
		field := "logs.handlers[" + strconv.Itoa(i) + "]"

		factory, found := logHandlersFactory.get(w.Type)
		if !found {
			f.AddReason(field+".type", locales.NotFound)
			continue
		}

		var ww logs.Handler
		var c func() error
		f.ApplyFilter(field, func(ff *filter.Filter) {
			ww, c = factory(w.Args, ff)
		})
		if f.HasError() {
			continue
		}
		if c != nil {
			cleanup = append(cleanup, c)
		}

		levels := w.Levels
		if len(levels) == 0 {
			levels = conf.Levels
		}
		for _, lv := range levels {
			m[lv] = append(m[lv], ww)
		}
	}

	d := make(map[logs.Level]logs.Handler, len(m))
	for _, l := range logs.AllLevels() {
		switch ws := m[l]; {
		case ws == nil:
			d[l] = handlers.NewNop()
		case len(ws) == 1:
			d[l] = ws[0]
		default:
			d[l] = handlers.Merge(ws...)
		}
	}

	return handlers.Dispatch(d), cleanup
}

// logsHandlerValidators 为内置 handler 提供无副作用的纯校验，供语法检测模式使用。
var logsHandlerValidators = map[string]func([]string, *filter.Filter){
	"file": validateFileLogsArgs,
	"smtp": validateSMTPLogsArgs,
	"term": validateTermLogsArgs,
}

func validateFileLogsArgs(args []string, f *filter.Filter) {
	if len(args) < 4 {
		f.AddReason("args", locales.InvalidValue)
		return
	}

	size, err := strconv.ParseInt(args[3], 10, 64)
	if err != nil {
		f.AddError("args", err)
		return
	}
	if size <= 0 {
		f.AddReason("args", locales.ShouldGreatThan(0))
		return
	}

	if len(args) >= 5 && args[4] != "text" && args[4] != "json" {
		f.AddReason("args[4]", locales.InvalidValue)
	}
}

func newFileLogsHandler(args []string, f *filter.Filter) (logs.Handler, func() error) {
	validateFileLogsArgs(args, f)
	if f.HasError() {
		return nil, nil
	}

	size, _ := strconv.ParseInt(args[3], 10, 64)
	w, err := writers.NewRotate(args[1], args[2], args[0], size)
	if err != nil {
		f.AddError("args", err)
		return nil, nil
	}

	if len(args) < 5 || args[4] == "text" {
		return handlers.NewText(w), w.Close
	}
	return handlers.NewJSON(w), w.Close
}

func validateSMTPLogsArgs(args []string, f *filter.Filter) {
	if len(args) < 5 {
		f.AddReason("args", locales.InvalidValue)
		return
	}
	if _, _, err := net.SplitHostPort(args[3]); err != nil {
		f.AddReason("args[3]", locales.InvalidValue)
		return
	}

	if len(args) >= 6 && args[5] != "text" && args[5] != "json" {
		f.AddReason("args[5]", locales.InvalidValue)
	}
}

func newSMTPLogsHandler(args []string, f *filter.Filter) (logs.Handler, func() error) {
	validateSMTPLogsArgs(args, f)
	if f.HasError() {
		return nil, nil
	}

	sendTo := strings.Split(args[4], ",")
	w := writers.NewSMTP(args[0], args[1], args[2], args[3], sendTo)

	if len(args) < 6 || args[5] == "text" {
		return handlers.NewText(w), nil
	}
	return handlers.NewJSON(w), nil
}

var colorMap = map[string]colors.Color{
	"default": colors.Default,
	"black":   colors.Black,
	"red":     colors.Red,
	"green":   colors.Green,
	"yellow":  colors.Yellow,
	"blue":    colors.Blue,
	"magenta": colors.Magenta,
	"cyan":    colors.Cyan,
	"white":   colors.White,
}

func validateTermLogsArgs(args []string, f *filter.Filter) {
	if len(args) < 1 {
		f.AddReason("args", locales.InvalidValue)
		return
	}

	switch strings.ToLower(args[0]) {
	case "stderr", "stdout":
	default:
		f.AddReason("args[0]", locales.InvalidValue)
		return
	}

	args = args[1:]
	if len(args) > 5 {
		f.AddReason("args", locales.InvalidValue)
		return
	}

	for index, arg := range args {
		a := strings.SplitN(arg, ":", 2)
		if len(a) != 2 || a[1] == "" {
			f.AddReason("args["+strconv.Itoa(1+index)+"]", locales.InvalidValue)
			return
		}
		if _, err := logs.ParseLevel(a[0]); err != nil {
			f.AddError("args["+strconv.Itoa(1+index)+"]", err)
			return
		}
		if _, found := colorMap[a[1]]; !found {
			f.AddReason("args["+strconv.Itoa(1+index)+"]", locales.InvalidValue)
			return
		}
	}
}

// args 参数格式如下：
// - 0 为输出通道，可以为 stdout 和 stderr；
// - 1-7 为 level 与颜色的配置，格式为 Info:green,Warn:yellow；
func newTermLogsHandler(args []string, f *filter.Filter) (logs.Handler, func() error) {
	validateTermLogsArgs(args, f)
	if f.HasError() {
		return nil, nil
	}

	var w io.Writer
	if strings.ToLower(args[0]) == "stderr" {
		w = os.Stderr
	} else {
		w = os.Stdout
	}

	cs := make([]handlers.TermOption, 0, len(args)-1)
	for _, arg := range args[1:] {
		a := strings.SplitN(arg, ":", 2)
		lv, _ := logs.ParseLevel(a[0])
		cs = append(cs, handlers.WithTermColor(lv, colorMap[a[1]]))
	}

	return handlers.NewTerm(w, cs...), nil
}

func newSystemLogsHandler(_ []string, _ *filter.Filter) (logs.Handler, func() error) {
	return system.New(), nil
}

func newStderrLogsErrorHandler() logs.ErrorHandler {
	return func(msg any) { fmt.Fprint(os.Stderr, msg) }
}
