// SPDX-FileCopyrightText: 2026 caixw
//
// SPDX-License-Identifier: MIT

// Package codecs 提供用于内容协商的编解码的实现
package codecs

import (
	"bytes"
	"encoding/gob"
	"encoding/json/v2"
	"encoding/xml"
	"io"

	"github.com/fxamacker/cbor/v2"
	"go.yaml.in/yaml/v4"

	"github.com/issue9/web/negotiation"
)

// Codec 编解码接口，T 为 [Codec.Marshal] 所接收的上下文类型
type Codec[T any] = negotiation.Codec[T]

type (
	codec[T any] struct {
		marshal   negotiation.MarshalFunc[T]
		unmarshal negotiation.UnmarshalFunc
	}

	nopCodec[T any]  struct{}
	cborCodec[T any] struct{}
	gobCodec[T any]  struct{}
	jsonCodec[T any] struct{}
	xmlCodec[T any]  struct{}
	yamlCodec[T any] struct{}
)

// NewCodec 声明一个媒体类型
func NewCodec[T any](m negotiation.MarshalFunc[T], u negotiation.UnmarshalFunc) Codec[T] {
	return &codec[T]{
		marshal:   m,
		unmarshal: u,
	}
}
func (m *codec[T]) Marshal(ctx T, v any) ([]byte, error) { return m.marshal(ctx, v) }
func (m *codec[T]) Unmarshal(r io.Reader, v any) error   { return m.unmarshal(r, v) }

// NewNOP 创建一个空的 [Codec] 实例
//
// 调用创建对象的方法都将返回 [negotiation.ErrUnsupported] 错误，名称也都为空。
func NewNOP[T any]() Codec[T]                          { return nopCodec[T]{} }
func (nopCodec[T]) Marshal(_ T, v any) ([]byte, error) { return nil, ErrUnsupported() }
func (nopCodec[T]) Unmarshal(r io.Reader, v any) error { return ErrUnsupported() }

// NewCBOR 提供对 [CBOR] 编码的支持
//
// [CBOR]: https://www.rfc-editor.org/rfc/rfc8949.html
func NewCBOR[T any]() Codec[T]                          { return cborCodec[T]{} }
func (cborCodec[T]) Marshal(_ T, v any) ([]byte, error) { return cbor.Marshal(v) }
func (cborCodec[T]) Unmarshal(r io.Reader, v any) error { return cbor.NewDecoder(r).Decode(v) }

// NewGOB 提供对 [GOB] 编码的支持
//
// [GOB]: https://pkg.go.dev/encoding/gob
func NewGOB[T any]() Codec[T]                          { return gobCodec[T]{} }
func (gobCodec[T]) Unmarshal(r io.Reader, v any) error { return gob.NewDecoder(r).Decode(v) }
func (gobCodec[T]) Marshal(_ T, v any) ([]byte, error) {
	w := new(bytes.Buffer)
	if err := gob.NewEncoder(w).Encode(v); err != nil {
		return nil, err
	}
	return w.Bytes(), nil
}

// NewJSON 提供对 JSON 编码的支持
func NewJSON[T any]() Codec[T]                          { return jsonCodec[T]{} }
func (jsonCodec[T]) Marshal(_ T, v any) ([]byte, error) { return json.Marshal(v) }
func (jsonCodec[T]) Unmarshal(r io.Reader, v any) error { return json.UnmarshalRead(r, v) }

// NewXML 提供对 XML 编码的支持
func NewXML[T any]() Codec[T]                          { return xmlCodec[T]{} }
func (xmlCodec[T]) Marshal(_ T, v any) ([]byte, error) { return xml.Marshal(v) }
func (xmlCodec[T]) Unmarshal(r io.Reader, v any) error { return xml.NewDecoder(r).Decode(v) }

// NewYAML 提供对 YAML 编码的支持
func NewYAML[T any]() Codec[T]                          { return yamlCodec[T]{} }
func (yamlCodec[T]) Marshal(_ T, v any) ([]byte, error) { return yaml.Marshal(v) }
func (yamlCodec[T]) Unmarshal(r io.Reader, v any) error { return yaml.NewDecoder(r).Decode(v) }
