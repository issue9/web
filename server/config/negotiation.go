// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package config

import (
	"net/http"
	"strconv"

	"github.com/issue9/filter"
	"github.com/issue9/mux/v10/header"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/negotiation/codecs"
)

type compressConfig struct {
	// Type content-type 的值
	//
	// 可以带通配符，比如 text/* 表示所有 text/ 开头的 content-type 都采用此压缩方法。
	Types []string `json:"types" xml:"type" yaml:"types" toml:"types" huml:"types" kdl:"types"`

	// IDs 压缩方法的 ID 列表
	//
	// 这些 ID 值必须是由 [RegisterCompressor] 注册的，否则无效，默认情况下支持以下类型：
	//  - deflate-default
	//  - deflate-best-compression
	//  - deflate-best-speed
	//  - gzip-default
	//  - gzip-best-compression
	//  - gzip-best-speed
	//  - compress-lsb-8
	//  - compress-msb-8
	//  - br-default
	//  - br-best-compression
	//  - br-best-speed
	//  - zstd-default
	ID string `json:"id" xml:"id,attr" yaml:"id" toml:"id" huml:"id" kdl:"id"`
}

type mediaTypeConfig struct {
	// 实际采用的解码方法
	//
	// 由 [RegisterMediaType] 注册而来。默认可用为：
	//
	//  - xml
	//  - cbor
	//  - json
	//  - form
	//  - gob
	//  - yaml
	//  - nop  没有具体实现的方法，对于上传等需要自行处理的情况可以指定此值。
	Target string `json:"target" yaml:"target" xml:"target,attr" toml:"target" huml:"target" kdl:"target"`

	// 媒体类型的名称
	Name string `json:"name" yaml:"name" xml:"name,attr" toml:"name" huml:"name" kdl:"name"`

	// 出错时的媒体类型
	Problem string `json:"problem,omitempty" yaml:"problem,omitempty" xml:"problem,attr,omitempty" toml:"problem,omitempty" huml:"problem,omitempty" kdl:"problem,omitempty"`

	// 绑定在特定的请求方法上
	Method string `json:"method,omitempty" yaml:"method,omitempty" xml:"method,attr,omitempty" toml:"method,omitempty" huml:"method,omitempty" kdl:"method,omitempty"`

	// 当 Method 的值为 [http.MethodPatch] 时此值表示可解析的对象类型
	//
	// 可用的值为：
	//  - 空值
	//  - patcher
	//  - merger
	PatchKind string `json:"patchKind,omitempty" yaml:"patchKind,omitempty" xml:"patchKind,attr,omitempty" toml:"patchKind,omitempty" huml:"patchKind,omitempty" kdl:"patchKind,omitempty"`
}

func (conf *configOf[T]) buildNegotiation(f *filter.Filter) {
	c := web.NewNegotiation(conf.languageTag, conf.config)

	for index, e := range conf.Compressors {
		if enc, found := compressorFactory.get(e.ID); !found {
			f.AddReason("compressions["+strconv.Itoa(index)+"].id", locales.NotFound)
		} else {
			c.AddCompressor(enc, e.Types...)
		}
	}

	conf.sanitizeMediaTypes(c, f)

	// 未配置任何媒体类型时，补一个默认的 JSON 类型，与 server.WithNegotiation(nil) 的默认行为一致；
	// 同时保留配置文件指定的 language/config，避免回退到默认配置绕过 FileSerializers/configDir/Language。
	if len(conf.MediaTypes) == 0 {
		mt := codecs.NewMediaType(codecs.NewJSON[*web.Context](), header.JSON, "application/problem+json", "", negotiation.PatchKindNone)
		c.AddMediaType(mt)
	}
}

func (conf *configOf[T]) sanitizeMediaTypes(c *web.Negotiation, f *filter.Filter) {
	seen := make(map[string]bool, len(conf.MediaTypes))
	for index, item := range conf.MediaTypes {
		field := "mediaTypes[" + strconv.Itoa(index) + "]"
		valid := true

		if item.Name == "" {
			f.AddReason(field+".name", locales.CanNotBeEmpty)
			valid = false
		} else if seen[item.Name] {
			f.AddReason(field+".name", locales.DuplicateValue)
			valid = false
		} else {
			seen[item.Name] = true
		}

		switch item.Method {
		case "", http.MethodPatch, "QUERY":
		default:
			f.AddReason(field+".method", locales.InvalidValue)
			valid = false
		}

		codec, found := codecFactory.get(item.Target)
		if !found {
			f.AddReason(field+".target", locales.NotFound)
			valid = false
		}

		kind := negotiation.PatchKindNone
		switch item.PatchKind {
		case "patcher":
			if item.Method != http.MethodPatch {
				f.AddReason(field+".patchKind", locales.InvalidValue)
				valid = false
			} else {
				kind = negotiation.PatchKindPatcher
			}
		case "merger":
			if item.Method != http.MethodPatch {
				f.AddReason(field+".patchKind", locales.InvalidValue)
				valid = false
			} else {
				kind = negotiation.PatchKindMerger
			}
		case "":
		default:
			f.AddReason(field+".patchKind", locales.InvalidValue)
			valid = false
		}

		// 上述任一校验失败都不能调用 AddMediaType：
		// name 为空或 patchKind 与 method 不匹配均会让 NewMediaType panic，重复名会让 AddMediaType panic。
		if valid {
			c.AddMediaType(negotiation.NewMediaType(codec, item.Name, item.Problem, item.Method, kind))
		}
	}

	conf.negotiation = c
}
