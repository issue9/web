// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package config

import (
	"testing"

	"github.com/issue9/assert/v6"
	"github.com/issue9/logs/v8"
	"github.com/issue9/logs/v8/handlers"
)

func TestLogsConfig_build(t *testing.T) {
	a := assert.New(t, false)

	e, f := buildFilter()
	conf := &logsConfig{}
	conf.build(f)
	a.False(f.HasError()).NotNil(conf.handler).Length(conf.cleanup, 0).
		Equal(conf.Levels, logs.AllLevels()).
		Empty(conf.Created).Empty(e)

	conf = &logsConfig{Levels: []logs.Level{logs.LevelWarn, logs.LevelError}, Created: true, ErrHandler: "stderr"}
	e, f = buildFilter()
	conf.build(f)
	a.False(f.HasError()).NotNil(conf.handler).Length(conf.cleanup, 0).
		Equal(conf.Levels, []logs.Level{logs.LevelWarn, logs.LevelError}).
		True(conf.Created).
		False(conf.Location).Empty(e)

	// 未注册的 errHandler 应返回错误，而不是对 nil 函数进行调用
	conf = &logsConfig{ErrHandler: "not-exists"}
	e, f = buildFilter()
	conf.build(f)
	a.True(f.HasError()).NotEmpty(e["errHandler"])
}

func TestLogsConfig_handlerFieldPrefix(t *testing.T) {
	a := assert.New(t, false)

	// build 模式下，handler 的错误名应带上 logs.handlers[i] 前缀以便定位
	conf := &logsConfig{
		Levels: []logs.Level{logs.LevelInfo},
		Handlers: []*logHandlerConfig{
			{Type: "term", Args: []string{"stdout", "erro:red"}},
			{Type: "file", Args: []string{"./testdata"}}, // 参数不足
		},
	}
	e, f := buildFilter()
	conf.build(f)
	a.True(f.HasError()).NotEmpty(e["logs.handlers[1].args"])

	// checkSyntax 模式下同样带前缀
	e, f = buildFilter()
	conf.checkSyntax(f)
	a.True(f.HasError()).NotEmpty(e["logs.handlers[1].args"])
}

func TestLogsConfig_buildHandler(t *testing.T) {
	a := assert.New(t, false)

	// len(Handlers) == 0
	conf := &logsConfig{}
	_, f := buildFilter()
	h, c := conf.buildHandler(f)
	a.False(f.HasError()).Equal(h, handlers.NewNop()).Nil(c)

	// len(Handlers) == 1
	conf = &logsConfig{
		Levels: []logs.Level{logs.LevelInfo, logs.LevelError},
		Handlers: []*logHandlerConfig{
			{Type: "file", Args: []string{"./testdata", "2006%i", "log", "1024", "text"}},
		},
	}
	_, f = buildFilter()
	h, c = conf.buildHandler(f)
	a.False(f.HasError()).NotNil(h).NotEqual(h, handlers.NewNop()).NotNil(c)

	// len(Handlers) > 1
	conf = &logsConfig{
		Levels: []logs.Level{logs.LevelInfo, logs.LevelError},
		Handlers: []*logHandlerConfig{
			{Type: "file", Args: []string{"./testdata", "2006%i", "log", "1024", "text"}},
			{Type: "term", Args: []string{"stderr", "erro:red"}},
		},
	}
	_, f = buildFilter()
	h, c = conf.buildHandler(f)
	a.False(f.HasError()).NotNil(h).NotEqual(h, handlers.NewNop()).NotNil(c)
}

func TestNewTermHandler(t *testing.T) {
	a := assert.New(t, false)

	e, f := buildFilter()
	w, c := newTermLogsHandler(nil, f)
	a.True(f.HasError()).Nil(w).Nil(c)
	a.NotEmpty(e["args"])

	e, f = buildFilter()
	w, c = newTermLogsHandler([]string{"no-output", "red"}, f)
	a.True(f.HasError()).Nil(w).Nil(c)
	a.NotEmpty(e["args[0]"])

	e, f = buildFilter()
	w, c = newTermLogsHandler([]string{"stdout", "color-error"}, f)
	a.True(f.HasError()).Nil(w).Nil(c)
	a.NotEmpty(e["args[1]"])

	e, f = buildFilter()
	w, c = newTermLogsHandler([]string{"stdout", "erro:red"}, f)
	a.False(f.HasError()).NotNil(w).Nil(c).Empty(e)
}

func TestNewFileLogsHandler(t *testing.T) {
	a := assert.New(t, false)

	// 参数不足
	e, f := buildFilter()
	h, c := newFileLogsHandler([]string{"./testdata"}, f)
	a.True(f.HasError()).Nil(h).Nil(c).NotEmpty(e["args"])

	// size 非数值
	e, f = buildFilter()
	h, c = newFileLogsHandler([]string{"./testdata", "2006%i", "log", "invalid", "text"}, f)
	a.True(f.HasError()).Nil(h).Nil(c).NotEmpty(e["args"])

	// size <= 0
	e, f = buildFilter()
	h, c = newFileLogsHandler([]string{"./testdata", "2006%i", "log", "0", "text"}, f)
	a.True(f.HasError()).Nil(h).Nil(c).NotEmpty(e["args"])

	// 非法格式
	e, f = buildFilter()
	h, c = newFileLogsHandler([]string{"./testdata", "2006%i", "log", "1024", "invalid"}, f)
	a.True(f.HasError()).Nil(h).Nil(c).NotEmpty(e["args[4]"])

	// 默认 text
	e, f = buildFilter()
	h, c = newFileLogsHandler([]string{"./testdata", "2006%i", "log", "1024"}, f)
	a.False(f.HasError()).NotNil(h).NotNil(c).Empty(e)

	// json 格式
	e, f = buildFilter()
	h, c = newFileLogsHandler([]string{"./testdata", "2006%i", "log", "1024", "json"}, f)
	a.False(f.HasError()).NotNil(h).NotNil(c).Empty(e)
}

func TestNewSMTPLogsHandler(t *testing.T) {
	a := assert.New(t, false)

	// 参数不足
	e, f := buildFilter()
	h, c := newSMTPLogsHandler([]string{"user", "pass"}, f)
	a.True(f.HasError()).Nil(h).Nil(c).NotEmpty(e["args"])

	// host 未带端口，writers.NewSMTP 会对该值 panic
	e, f = buildFilter()
	h, c = newSMTPLogsHandler([]string{"user", "pass", "subject", "localhost", "a@example.com"}, f)
	a.True(f.HasError()).Nil(h).Nil(c).NotEmpty(e["args[3]"])

	// 恰好 6 个参数，之前会读取越界的 args[6]
	e, f = buildFilter()
	h, c = newSMTPLogsHandler([]string{"user", "pass", "subject", "localhost:25", "a@example.com", "text"}, f)
	a.False(f.HasError()).NotNil(h).Nil(c).Empty(e)

	// 非法格式
	e, f = buildFilter()
	h, c = newSMTPLogsHandler([]string{"user", "pass", "subject", "localhost:25", "a@example.com", "invalid"}, f)
	a.True(f.HasError()).Nil(h).Nil(c).NotEmpty(e["args[5]"])
}
