// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package config

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/issue9/assert/v6"
	"github.com/issue9/filter"
	"github.com/issue9/mux/v10/header"
	"golang.org/x/text/language"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
)

func TestConfigOf_buildNegotiation(t *testing.T) {
	a := assert.New(t, false)

	conf := &configOf[empty]{
		Compressors: []*compressConfig{
			{Types: []string{"text/*", "application/*"}, ID: "compress-msb-8"},
			{Types: []string{"text/*"}, ID: "br-default"},
			{Types: []string{"application/*"}, ID: "gzip-default"},
		},
	}
	e, f := buildFilter()
	conf.buildNegotiation(f)
	a.False(f.HasError()).Empty(e)

	conf = &configOf[empty]{
		Compressors: []*compressConfig{
			{Types: []string{"text/*"}, ID: "compress-msb-8"},
			{Types: []string{"text/*"}, ID: "not-exists-id"},
		},
	}
	e, f = buildFilter()
	conf.buildNegotiation(f)
	a.True(f.HasError()).NotEmpty(e["compressions[1].id"])
}

func TestConfigOf_sanitizeMediaTypes(t *testing.T) {
	a := assert.New(t, false)

	conf := &configOf[empty]{
		MediaTypes: []*mediaTypeConfig{
			{Target: "json", Name: "application/json"},
			{Target: "xml", Name: "application/xml"},
		},
	}
	e, f := buildFilter()
	conf.buildNegotiation(f)
	a.False(f.HasError()).NotNil(conf.negotiation).Empty(e)

	conf = &configOf[empty]{
		MediaTypes: []*mediaTypeConfig{
			{Target: "json", Name: "application/json"},
			{Target: "not-exists", Name: "application/not-exists"},
		},
	}
	e, f = buildFilter()
	conf.buildNegotiation(f)
	a.True(f.HasError()).
		Equal(e, filter.Map{"mediaTypes[1].target": []web.LocaleStringer{locales.NotFound}})
}

func TestConfigOf_sanitizeMediaTypes_validation(t *testing.T) {
	a := assert.New(t, false)

	// 用 exitOnError=false 的过滤器，一次收集所有错误
	collect := func(mt []*mediaTypeConfig) (filter.Map, *configOf[empty]) {
		e, c := filter.CreateMapCollector()
		f := filter.New("", false, c)
		conf := &configOf[empty]{MediaTypes: mt}
		conf.sanitizeMediaTypes(web.NewNegotiation(systemLanguage, nil), f)
		return e, conf
	}

	// 空 Name、非法 Method、重复 Name、非法 patchKind 全部一次报出，且不能 panic
	e, _ := collect([]*mediaTypeConfig{
		{Target: "json", Name: "", Method: ""},
		{Target: "json", Name: "application/json", Method: http.MethodGet},
		{Target: "json", Name: "application/json", PatchKind: "patcher"}, // 重复名 + patchKind 与 method 不匹配
		{Target: "json", Name: "application/xml", PatchKind: "unknown"},
	})
	a.True(len(e) > 0).
		NotEmpty(e["mediaTypes[0].name"]).   // CanNotBeEmpty
		NotEmpty(e["mediaTypes[1].method"]). // InvalidValue
		NotEmpty(e["mediaTypes[2].name"]).   // DuplicateValue
		NotEmpty(e["mediaTypes[2].patchKind"]).
		NotEmpty(e["mediaTypes[3].patchKind"])

	// patcher/merger 仅在 PATCH 下有效，且合法时正常添加
	e, conf := collect([]*mediaTypeConfig{
		{Target: "json", Name: "application/json", Method: http.MethodPatch, PatchKind: "patcher"},
		{Target: "json", Name: "application/merge-patch+json", Method: http.MethodPatch, PatchKind: "merger"},
		{Target: "json", Name: "application/query", Method: "QUERY"},
	})
	a.Empty(e).NotNil(conf.negotiation)
}

// 即使没有配置压缩与媒体类型，也应生成携带配置目录和语言的 negotiation，
// 否则 server.WithNegotiation(nil) 会回退到默认配置，绕过 FileSerializers/configDir 与语言设置。
func TestConfigOf_buildNegotiation_empty(t *testing.T) {
	a := assert.New(t, false)

	conf := &configOf[empty]{
		dir:             "./testdata",
		languageTag:     language.MustParse("zh-Hant"),
		FileSerializers: []string{"yaml"},
	}
	e, f := buildFilter()
	conf.buildConfig(f)
	conf.buildNegotiation(f)
	a.False(f.HasError()).Empty(e)
	a.NotNil(conf.negotiation)

	a.Equal(conf.negotiation.Language(), language.MustParse("zh-Hant")).
		Same(conf.negotiation.Config(), conf.config)

	// 未配置媒体类型时仍应有一个默认的 JSON 类型
	mt, _, err := conf.negotiation.ContentType(header.JSON, "")
	a.NotError(err).NotNil(mt).Equal(mt.Name(), header.JSON)
}

func TestConfigOf_buildNegotiation_allErrors(t *testing.T) {
	a := assert.New(t, false)

	// compressions 字段名正确，且多个错误一次收集
	e, c := filter.CreateMapCollector()
	f := filter.New("", false, c)
	conf := &configOf[empty]{
		Compressors: []*compressConfig{
			{Types: []string{"text/*"}, ID: "not-exists-1"},
			{Types: []string{"text/*"}, ID: "not-exists-2"},
		},
		MediaTypes: []*mediaTypeConfig{
			{Target: "not-exists", Name: "application/json"},
		},
	}
	conf.buildNegotiation(f)
	a.True(f.HasError()).
		NotEmpty(e["compressions[0].id"]).
		NotEmpty(e["compressions[1].id"]).
		NotEmpty(e["mediaTypes[0].target"])
}

// 正常加载遇错即停（不产生副作用），语法检测模式收集全部错误（同样无副作用）
func TestConfig_filterExitOnError(t *testing.T) {
	a := assert.New(t, false)

	newConf := func(logDir string) *configOf[empty] {
		// cache 类型非法（触发 buildCache 错误）与 file handler（有创建目录副作用）同时存在，
		// 有错时不应创建日志目录。
		return &configOf[empty]{
			Cache:    &cacheConfig{Type: "not-exists"},
			Logs:     &logsConfig{Handlers: []*logHandlerConfig{{Type: "file", Args: []string{logDir, "2006%i", "log", "1024", "text"}}}},
			Timezone: "undefined",
		}
	}

	// 正常加载：遇错即停，只报第一个错误，后续 buildLogs/buildTimezone 被短路
	dir := t.TempDir()
	logDir := filepath.Join(dir, "logs")
	e := newConf(logDir).filter()
	a.NotEmpty(e).
		NotEmpty(e["o.cache.type"]).
		NotContains(e, "o.timezone")
	_, err := os.Stat(logDir)
	a.ErrorIs(err, fs.ErrNotExist)

	// 语法检测：收集全部错误，且因走 checkSyntax 不创建日志目录
	dir = t.TempDir()
	logDir = filepath.Join(dir, "logs")
	conf := newConf(logDir)
	conf.syntaxOnly = true
	e = conf.filter()
	a.NotEmpty(e).
		NotEmpty(e["o.cache.type"]).
		NotEmpty(e["o.timezone"])
	_, err = os.Stat(logDir)
	a.ErrorIs(err, fs.ErrNotExist)
}
