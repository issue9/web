// SPDX-FileCopyrightText: 2025-2026 caixw
//
// SPDX-License-Identifier: MIT

package orderedmap

import (
	"encoding/json/v2"
	"maps"
	"testing"

	"github.com/issue9/assert/v6"
	"go.yaml.in/yaml/v4"
)

var (
	_ json.Marshaler = &OrderedMap[int]{}
	_ yaml.Marshaler = &OrderedMap[int]{}
)

func TestOrderedMap(t *testing.T) {
	a := assert.New(t, false)

	m := New[int](10)
	a.Equal(m.Len(), 0)

	m.Set("a", 1)
	m.Set("b", 2)
	m.Set("c", 3)
	a.Equal(m.Len(), 3).
		Equal(maps.Collect(m.Iter()), map[string]int{"a": 1, "b": 2, "c": 3})

	v, f := m.Get("b")
	a.True(f).Equal(v, 2)

	m.Delete("b")
	a.Equal(m.Len(), 2)
	_, f = m.Get("b")
	a.False(f).
		Equal(maps.Collect(m.Iter()), map[string]int{"a": 1, "c": 3})
}

func TestOrderedMap_Marshal(t *testing.T) {
	a := assert.New(t, false)

	om := New[int](10)
	a.Equal(om.Len(), 0)

	om.Set("a\"b", 1)
	om.Set("b", 2)
	om.Set("c", 3)

	t.Run("JSON", func(t *testing.T) {
		a := a.New(t)
		data, err := om.MarshalJSON()
		a.NotError(err).Equal(string(data), `{"a\"b":1,"b":2,"c":3}`)
	})

	t.Run("YAML", func(t *testing.T) {
		a := a.New(t)
		data, err := yaml.Marshal(om)
		a.NotError(err).Equal(string(data), "a\"b: 1\nb: 2\nc: 3\n")

		// 作为结构体字段嵌套时必须是真正的 YAML mapping，而非块标量字符串。
		data, err = yaml.Marshal(struct {
			Paths *OrderedMap[int] `yaml:"paths"`
		}{Paths: om})
		a.NotError(err).Equal(string(data), "paths:\n    a\"b: 1\n    b: 2\n    c: 3\n")

		var got struct {
			Paths map[string]int `yaml:"paths"`
		}
		a.NotError(yaml.Unmarshal(data, &got)).Equal(got.Paths, map[string]int{"a\"b": 1, "b": 2, "c": 3})
	})
}

func TestOrderedMap_MarshalNil(t *testing.T) {
	a := assert.New(t, false)

	var om *OrderedMap[int]
	var empty = New[int](0)

	t.Run("JSON", func(t *testing.T) {
		a := a.New(t)
		data, err := om.MarshalJSON()
		a.NotError(err).Equal(string(data), `null`)

		data, err = empty.MarshalJSON()
		a.NotError(err).Equal(string(data), `{}`)
	})

	t.Run("YAML", func(t *testing.T) {
		a := a.New(t)
		v, err := om.MarshalYAML()
		a.NotError(err).Nil(v)

		data, err := yaml.Marshal(om)
		a.NotError(err).Equal(string(data), "null\n")

		data, err = yaml.Marshal(empty)
		a.NotError(err).Equal(string(data), "{}\n")
	})
}

func TestOrderedMap_MarshalNest(t *testing.T) {
	a := assert.New(t, false)

	m := New[any](10)
	m.Set("a", 1)
	m.Set("b: c", []string{"x", "y"})
	nested := New[string](2)
	nested.Set("z", "last")
	nested.Set("x", "first")
	m.Set("nested", nested)

	t.Run("JSON", func(t *testing.T) {
		data, err := json.Marshal(m)
		a.NotError(err).Equal(data, []byte(`{"a":1,"b: c":["x","y"],"nested":{"z":"last","x":"first"}}`))
	})

	t.Run("YAML", func(t *testing.T) {
		// 返回值应为 MappingNode，键/值按插入顺序成对排列，且特殊键名与嵌套值都能正确编码。
		v, err := m.MarshalYAML()
		a.NotError(err)
		node, ok := v.(*yaml.Node)
		a.True(ok).Equal(node.Kind, yaml.MappingNode).Equal(len(node.Content), m.Len()*2)
		a.Equal(node.Content[0].Value, "a").Equal(node.Content[1].Value, "1")
		a.Equal(node.Content[2].Value, "b: c").Equal(node.Content[3].Kind, yaml.SequenceNode)
		a.Equal(node.Content[4].Value, "nested").Equal(node.Content[5].Kind, yaml.MappingNode)

		data, err := yaml.Marshal(m)
		a.NotError(err).Equal(string(data), `a: 1
'b: c':
    - x
    - "y"
nested:
    z: last
    x: first
`)
	})
}
