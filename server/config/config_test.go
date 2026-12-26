// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/issue9/filter"
	"github.com/issue9/localeutil"
	"golang.org/x/text/language"

	"github.com/issue9/web/locales"
)

var systemLanguage language.Tag

func init() {
	var err error
	systemLanguage, err = localeutil.DetectUserLanguageTag()
	if err != nil {
		panic(err)
	}
}

type empty struct{}

type userData struct {
	ID int `json:"id" yaml:"id" xml:"id,attr" toml:"id" huml:"id" kdl:"id"`
}

func (u *userData) FilterConfig(f *filter.Filter) {
	f.Apply("id", &u.ID, filter.V2R(locales.ShouldGreatThan(0), func(id int) bool { return id > 0 }))
}

func buildFilter() (filter.Map, *filter.Filter) {
	m, c := filter.CreateMapCollector()
	return m, filter.New("", true, c)
}

func TestLoad(t *testing.T) {
	a := assert.New(t, false)

	s, data, err := LoadHTTP[empty]("./testdata", "web.yaml", "app", "1.0.0")
	a.NotError(err).NotNil(s).Equal(data, empty{}).
		StrictEqual(s.ID(), "app").StrictEqual(s.Version(), "1.0.0")

	s, data, err = LoadHTTP[empty]("./testdata/not-exists", "web.yaml", "app", "1.0.0")
	a.ErrorIs(err, fs.ErrNotExist).Nil(s).Equal(data, empty{})
}

func TestConfig_filter(t *testing.T) {
	a := assert.New(t, false)

	conf := &configOf[empty]{}
	a.Nil(conf.filter()).
		Equal(conf.languageTag, systemLanguage).
		NotNil(conf.HTTP).
		Equal(conf.location, time.Local)

	// 已经指定了 Language
	conf = &configOf[empty]{Language: "zh-hans"}
	a.Nil(conf.filter()).
		NotEqual(conf.languageTag, systemLanguage)
}

func TestConfig_buildTimezone(t *testing.T) {
	a := assert.New(t, false)
	e, f := buildFilter()

	conf := &configOf[empty]{}
	conf.buildTimezone(f)
	a.False(f.HasError()).Equal(conf.location, time.Local)

	conf = &configOf[empty]{Timezone: "Asia/Shanghai"}
	conf.buildTimezone(f)
	a.False(f.HasError()).NotNil(conf.location)

	conf = &configOf[empty]{Timezone: "undefined"}
	conf.buildTimezone(f)
	a.True(f.HasError()).
		Length(e["timezone"], 1) // 有一条错误信息
}

// valueUserData 以值类型实现 [ConfigFilter]，用于验证零值用户数据也会执行校验。
type valueUserData struct {
	ID int `yaml:"id" json:"id"`
}

func (u valueUserData) FilterConfig(f *filter.Filter) {
	f.Apply("id", &u.ID, filter.V2R(locales.ShouldGreatThan(0), func(id int) bool { return id > 0 }))
}

func TestConfig_buildIDGen(t *testing.T) {
	a := assert.New(t, false)

	conf := &configOf[empty]{}
	e, f := buildFilter()
	conf.buildIDGen(f)
	a.False(f.HasError()).NotNil(conf.idGenerator).Equal(conf.IDGenerator, "date").Empty(e)

	// 未注册的生成器应报错，而不是静默回退到默认生成器
	conf = &configOf[empty]{IDGenerator: "not-exists"}
	e, f = buildFilter()
	conf.buildIDGen(f)
	a.True(f.HasError()).Nil(conf.idGenerator).NotEmpty(e["idGenerator"])
}

func TestConfig_buildConfig(t *testing.T) {
	a := assert.New(t, false)

	// FileSerializers 为空时，应支持全部已注册的序列化方式
	conf := &configOf[empty]{dir: "./testdata"}
	e, f := buildFilter()
	conf.buildConfig(f)
	a.False(f.HasError()).NotNil(conf.config).
		Equal(len(conf.config.Serializers()), len(buildSerializerFromFactory())).Empty(e)

	// 指定部分序列化器时，仅支持指定的那些
	conf = &configOf[empty]{dir: "./testdata", FileSerializers: []string{"yaml"}}
	e, f = buildFilter()
	conf.buildConfig(f)
	a.False(f.HasError()).NotNil(conf.config).
		Equal(len(conf.config.Serializers()), 2). // yaml 对应 .yaml 和 .yml
		True(conf.config.Serializers().Exists(".yaml")).Empty(e)

	// 未注册的序列化器应报错
	conf = &configOf[empty]{dir: "./testdata", FileSerializers: []string{"not-exists"}}
	e, f = buildFilter()
	conf.buildConfig(f)
	a.True(f.HasError()).NotEmpty(e["fileSerializers[0]"])
}

func TestConfig_filterUser(t *testing.T) {
	a := assert.New(t, false)

	// 用户配置为零值，也应调用 ConfigFilter 进行校验
	conf := &configOf[valueUserData]{}
	e := conf.filter()
	a.NotEmpty(e).NotEmpty(e["o.user.id"])

	// 用户配置非 nil 指针且字段为零值，也应调用 ConfigFilter
	confPtr := &configOf[*userData]{User: &userData{ID: 0}}
	e = confPtr.filter()
	a.NotEmpty(e).NotEmpty(e["o.user.id"])

	// 用户未配置（nil 指针），跳过校验且不 panic
	confPtr = &configOf[*userData]{}
	a.Nil(confPtr.filter())
}

func TestCheckConfigSyntax(t *testing.T) {
	a := assert.New(t, false)

	dir := t.TempDir()
	logDir := filepath.Join(dir, "logs")

	// 语法正确时，不应创建日志目录（file handler 有创建目录的副作用）
	content := "logs:\n  handlers:\n    - type: file\n      args:\n        - " + logDir + "\n        - 2006%i\n        - log\n        - 1024\n        - text\n"
	a.NotError(os.WriteFile(filepath.Join(dir, "web.yaml"), []byte(content), 0o600))
	a.NotError(CheckConfigSyntax(dir, "web.yaml"))
	_, err := os.Stat(logDir)
	a.ErrorIs(err, fs.ErrNotExist)

	// 语法错误时仍应返回错误
	content = "logs:\n  handlers:\n    - type: file\n      args:\n        - " + logDir + "\n        - 2006%i\n        - log\n        - 0\n        - text\n"
	a.NotError(os.WriteFile(filepath.Join(dir, "web.yaml"), []byte(content), 0o600))
	a.Error(CheckConfigSyntax(dir, "web.yaml"))
	_, err = os.Stat(logDir)
	a.ErrorIs(err, fs.ErrNotExist)
}

func TestNewPrinter(t *testing.T) {
	a := assert.New(t, false)
	p, err := NewPrinter("*.yaml", locales.Locales...)
	a.NotError(err).NotNil(p)
}
