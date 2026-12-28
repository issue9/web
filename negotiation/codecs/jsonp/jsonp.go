// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

// Package jsonp JSONP 序列化操作
package jsonp

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"strings"
	"unique"

	"github.com/issue9/errwrap"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/problems"
)

// ProblemCallbackUnset 表示查询参数中没有 key 指定的参数或是参数值为空时的应该返回的 [web.Problem]
var ProblemCallbackUnset = unique.Make("callback-unset")

// ProblemCallbackInvalid 表示查询参数中的回调函数名不合法时的应该返回的 [web.Problem]
var ProblemCallbackInvalid = unique.Make("callback-invalid")

type jsonp string

// New 提供对 JSONP 编码的支持
//
// key 用于指定回调函数在地址中的名称
func New(key string) web.Codec { return jsonp(key) }

func (j jsonp) Marshal(ctx *web.Context, v any) ([]byte, error) {
	if ctx == nil {
		panic("ctx 不能为空")
	}

	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}

	q, err := ctx.Queries(true)
	if err != nil {
		return data, err
	}

	callback := q.String(string(j), "")
	if callback == "" {
		return nil, problems.NewError(ProblemCallbackUnset, locales.NewFieldError(string(j), locales.CanNotBeEmpty))
	}
	if !validCallback(callback) {
		return nil, problems.NewError(ProblemCallbackInvalid, locales.NewFieldError(string(j), locales.InvalidValue))
	}

	b := errwrap.NewStringsBuilder()
	b.WString(callback).WByte('(').WBytes(data).WByte(')')
	return []byte(b.Writer.String()), b.Err
}

// 判断 callback 是否为合法的 JS 标识符（允许点号分隔的命名空间），
// 避免将任意查询参数直接拼入 JS 造成 XSS 注入。
func validCallback(s string) bool {
	if s == "" {
		return false
	}

	for seg := range strings.SplitSeq(s, ".") {
		if seg == "" {
			return false
		}
		for i := 0; i < len(seg); i++ {
			c := seg[i]
			switch {
			case c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
			case c >= '0' && c <= '9' && i > 0:
			default:
				return false
			}
		}
	}
	return true
}

func (j jsonp) Unmarshal(r io.Reader, v any) error { return json.UnmarshalRead(r, v) }

// Install 安装 JSONP 需要的基本环境
func Install(s *web.Server) {
	// 按 Server 判断是否已安装，不能用包级 sync.Once，
	// 否则同一进程内的第二个 Server 会缺少 JSONP 相关的 Problem 定义。
	if !s.Problems().Exists(ProblemCallbackUnset) {
		s.Problems().Add("", &problems.Item{
			ID:     ProblemCallbackUnset,
			Type:   "callback-unset",
			Status: http.StatusBadRequest,
			Title:  web.Phrase("the jsonp callback is unset"),
		})
	}
	if !s.Problems().Exists(ProblemCallbackInvalid) {
		s.Problems().Add("", &problems.Item{
			ID:     ProblemCallbackInvalid,
			Type:   "callback-invalid",
			Status: http.StatusBadRequest,
			Title:  web.Phrase("the jsonp callback is invalid"),
		})
	}
}
