// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package config

import (
	"strconv"

	"github.com/issue9/config"
	"github.com/issue9/filter"

	"github.com/issue9/web"
)

type fileSerializer struct {
	exts []string // 支持的扩展名
	s    config.Serializer
}

func (conf *configOf[T]) buildConfig(f *filter.Filter) {
	// 为空表示支持所有已注册的序列化方式，与字段注释保持一致。
	ss := buildSerializerFromFactory()
	if len(conf.FileSerializers) > 0 {
		ss = make(config.Serializers, len(conf.FileSerializers))
		for i, name := range conf.FileSerializers {
			s, found := fileSerializerFactory.get(name)
			if !found {
				f.AddReason("fileSerializers["+strconv.Itoa(i)+"]", web.Phrase("not found serialization function for %s", name))
				return
			}
			ss.Add(s.s, s.exts...)
		}
	}

	c, err := config.BuildDir(ss, conf.dir)
	if err != nil {
		f.AddError("dir", err)
	}

	conf.config = c
}

func loadConfig[T comparable](configDir, filename string, syntaxOnly bool) (*configOf[T], error) {
	c, err := config.BuildDir(buildSerializerFromFactory(), configDir)
	if err != nil {
		return nil, err
	}

	conf := &configOf[T]{dir: configDir, syntaxOnly: syntaxOnly}
	if err := c.Load(filename, conf); err != nil {
		return nil, err
	}

	if f := conf.filter(); f != nil {
		return nil, web.NewError("file %[1]s has following errors:\n%[2]s", filename, f)
	}
	return conf, nil
}

func buildSerializerFromFactory() config.Serializers {
	s := make(config.Serializers, len(fileSerializerFactory.items))
	for _, item := range fileSerializerFactory.items {
		s.Add(item.s, item.exts...)
	}
	return s
}
