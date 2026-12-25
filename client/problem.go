// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

package client

import "github.com/issue9/web/problems"

// Problem [problems.Problem] 的修改版本
//
// E 表示 [Problem.Extensions] 的类型，大部分情况下使用 any 即可，也可以指定具体的扩展类型以获得类型安全的解析结果。
type Problem[E any] struct {
	XMLName struct{} `xml:"urn:ietf:rfc:7807 problem" form:"-" cbor:"-" json:"-" html:"-" yaml:"-"`

	Type       string           `json:"type" xml:"type" form:"type" cbor:"type" yaml:"type"`
	Title      string           `json:"title" xml:"title" form:"title" cbor:"title" yaml:"title"`
	Detail     string           `json:"detail,omitempty" xml:"detail,omitempty" form:"detail,omitempty" cbor:"detail,omitempty" yaml:"detail,omitempty"`
	Instance   string           `json:"instance,omitempty" xml:"instance,omitempty" form:"instance,omitempty" cbor:"instance,omitempty" yaml:"instance,omitempty"`
	Status     int              `json:"status,omitempty" xml:"status,omitempty" form:"status,omitempty" cbor:"status,omitempty" yaml:"status,omitempty"`
	Params     []problems.Param `json:"params,omitempty" xml:"params>i,omitempty" form:"params,omitempty" cbor:"params,omitempty" yaml:"params,omitempty"`
	Extensions E                `json:"extensions,omitempty" xml:"extensions,omitempty" form:"extensions,omitempty" cbor:"extensions,omitempty" yaml:"extensions,omitempty"`
}
