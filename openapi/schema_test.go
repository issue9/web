// SPDX-FileCopyrightText: 2024-2026 caixw
//
// SPDX-License-Identifier: MIT

package openapi

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/issue9/assert/v6"

	"github.com/issue9/web"
)

type State int8

func (ss State) OpenAPISchema(s *Schema) {
	s.Type = TypeString
	s.Enum = []any{"1", "2"}
}

type schemaObject1 struct {
	object
	Root string
	T    time.Time
	X    string  `openapi:"-"`
	Y    string  `openapi:"integer"`
	Z    *object `openapi:"string,date"`

	S1 State  `openapi:"integer" json:"s1"`
	S2 *State `comment:"s2" json:"s2" xml:"S2"`
	S3 State
	S4 []State `json:"s4" xml:"s44>s4"`

	unExported bool
}

type schemaObject2 struct {
	schemaObject1
}

type schemaObject3 struct {
	X int
}

func (*schemaObject3) OpenAPISchema(s *Schema) {
	s.Type = TypeString
}

type schemaNode struct {
	schemaBase
	Name     string       `json:"name"`
	Parent   *schemaNode  `json:"parent"`
	Children []schemaNode `json:"children"`
}

type schemaBase struct {
	ID int `json:"id"`
}

type schemaPage struct {
	Count int `json:"count"`
	*schemaBase
	Nodes  schemaNodes           `json:"nodes"`
	Map    map[string]schemaLeaf `json:"map"`
	Inline struct {
		X int `json:"x"`
	} `json:"inline"`
}

type schemaNodes []schemaNode

type schemaLeaf struct{ Name string }

type schemaTree map[string]*schemaTree

type schemaEmbedSelf struct {
	*schemaEmbedSelf
	X int
}

type schemaEmbedA struct {
	*schemaEmbedB
	A int
}

type schemaEmbedB struct {
	*schemaEmbedA
	B int
}

type schemaEmbedLeft struct {
	schemaBase
	L int
}

type schemaEmbedRight struct {
	schemaBase
	R int
}

func TestOfSchema(t *testing.T) {
	a := assert.New(t, false)

	a.PanicString(func() {
		AllOfSchema(nil, nil)
	}, "参数 v 必不可少")

	s := AnyOfSchema(web.Phrase("lang"), nil, "1", 0)
	a.Length(s.AnyOf, 2).
		Empty(s.Type).
		Equal(s.AnyOf[0].Type, TypeString).
		Equal(s.AnyOf[0].Default, "1").
		Equal(s.AnyOf[1].Type, TypeInteger).
		Nil(s.AnyOf[1].Default)

	s = OneOfSchema(web.Phrase("lang"), nil, true, uint(2))
	a.Length(s.OneOf, 2).
		Empty(s.Type).
		Equal(s.OneOf[0].Type, TypeBoolean).
		Equal(s.OneOf[0].Default, true).
		Equal(s.OneOf[1].Type, TypeInteger)

	s = AllOfSchema(web.Phrase("lang"), nil, "1", 2)
	a.Length(s.AllOf, 2).
		Empty(s.Type).
		Equal(s.AllOf[0].Type, TypeString).
		Equal(s.AllOf[1].Type, TypeInteger)
}

func TestDocument_newSchema(t *testing.T) {
	a := assert.New(t, false)
	ss := newServer(a)
	d := New(ss, web.Phrase("desc"))

	s := d.newSchema(5)
	a.Equal(s.Type, TypeInteger).
		Nil(s.Ref).
		Equal(s.Default, 5)

	s = d.newSchema([]int{5, 6})
	a.Equal(s.Type, TypeArray).
		Equal(s.Items.Type, TypeInteger).
		Equal(s.Default, []int{5, 6})

	a.Nil(d.newSchema(nil))

	s = d.newSchema(map[string]float32{"1": 3.2})
	a.Equal(s.Type, TypeObject).
		Nil(s.Ref).
		NotNil(s.AdditionalProperties).
		Equal(s.AdditionalProperties.Type, TypeNumber)

	// 指针实现 OpenAPISchema
	s = d.newSchema(schemaObject3{})
	a.Equal(s.Type, TypeObject)
	s = d.newSchema(&schemaObject3{})
	a.Equal(s.Type, TypeString)
	so := &schemaObject3{}
	s = d.newSchema(&so) // ** schemaObject{}
	a.Equal(s.Type, TypeObject)

	// 值类型实现 OpenAPISchema
	s = d.newSchema(State(5))
	a.Equal(s.Type, TypeString)
	sss := State(5)
	s = d.newSchema(&sss)
	a.Equal(s.Type, TypeString)
	ssss := &sss
	s = d.newSchema(&ssss) // ** State
	a.Equal(s.Type, TypeInteger)

	s = d.newSchema(&object{})
	a.Equal(s.Type, TypeObject).
		NotZero(s.Ref.Ref).
		Length(s.Properties, 3).
		Equal(s.Properties["id"].Type, TypeInteger).
		Equal(s.Properties["id"].XML.Name, "Id").
		Nil(s.Properties["Items"].XML).
		Equal(s.Properties["Items"].Type, TypeArray).
		NotZero(s.Properties["Items"].Items.Ref.Ref) // 引用了 object

	s = d.newSchema(schemaObject1{})
	a.Equal(s.Type, TypeObject).
		NotZero(s.Ref.Ref).
		Nil(s.Default).
		Length(s.Properties, 11).
		Equal(s.Properties["id"].Type, TypeInteger).
		Equal(s.Properties["Root"].Type, TypeString).
		Equal(s.Properties["T"].Type, TypeString).
		Equal(s.Properties["T"].Format, FormatDateTime).
		Equal(s.Properties["Y"].Type, TypeInteger).
		Equal(s.Properties["Z"].Type, TypeString).
		Equal(s.Properties["Z"].Format, FormatDate).
		Equal(s.Properties["s1"].Type, TypeInteger). // openapi 标签优先于 OpenAPISchema
		Equal(s.Properties["s2"].Type, TypeString).  // OpenAPISchema 接口
		Equal(s.Properties["s2"].XML.Name, "S2").
		Equal(s.Properties["s2"].Enum, []any{"1", "2"}).
		Equal(s.Properties["s2"].Description, web.Phrase("s2")). // 注释可正确获取
		Equal(s.Properties["S3"].Type, TypeString).
		Nil(s.Properties["S3"].XML).
		Equal(s.Properties["S3"].Enum, []any{"1", "2"}).
		Equal(s.Properties["s4"].Type, TypeArray).
		Equal(s.Properties["s4"].XML.Name, "s44").
		True(s.Properties["s4"].XML.Wrapped).
		Equal(s.Properties["s4"].Items.XML.Name, "s4")

	s = d.newSchema(schemaObject2{})
	a.Equal(s.Type, TypeObject).
		NotZero(s.Ref.Ref).
		Length(s.Properties, 11).
		Equal(s.Properties["id"].Type, TypeInteger).
		Equal(s.Properties["Root"].Type, TypeString).
		Equal(s.Properties["T"].Type, TypeString).
		Equal(s.Properties["T"].Format, FormatDateTime)

	// 数组中包含对数组本身元素的引用
	s = d.newSchema([]*object{})
	a.Equal(s.Type, TypeArray)

	// Map 中包含对 map 元素的引用
	s = d.newSchema(map[string]*object{"a": &object{}})
	a.Equal(s.Type, TypeObject)
}

func TestDocument_newSchema_ref(t *testing.T) {
	const prefix = "github.com.issue9.web.openapi."

	a := assert.New(t, false)
	keys := func(s *Schema) []string { return slices.Sorted(maps.Keys(s.Properties)) }

	// 不同类型的根元素，都应该将相关的类型写入 components
	for _, v := range []any{
		schemaPage{}, &schemaPage{}, []schemaPage{}, []*schemaPage{}, map[string]schemaPage{}, map[string]*schemaPage{},
	} {
		d := New(newServer(a), web.Phrase("desc"))
		d.newSchema(v).addToComponents(d.components)

		schemas := d.components.schemas
		a.Equal(slices.Sorted(maps.Keys(schemas)), []string{prefix + "schemaLeaf", prefix + "schemaNode", prefix + "schemaPage"})

		page := schemas[prefix+"schemaPage"]
		a.Equal(keys(page), []string{"count", "id", "inline", "map", "nodes"}).
			Equal(page.Properties["nodes"].Items.Ref.Ref, prefix+"schemaNode").
			Equal(page.Properties["map"].AdditionalProperties.Ref.Ref, prefix+"schemaLeaf").
			Nil(page.Properties["inline"].Ref).
			Equal(keys(page.Properties["inline"]), []string{"x"})

		node := schemas[prefix+"schemaNode"]
		a.Equal(keys(node), []string{"children", "id", "name", "parent"}).
			Equal(node.Properties["parent"].Ref.Ref, prefix+"schemaNode").
			Equal(node.Properties["children"].Items.Ref.Ref, prefix+"schemaNode")

		// 字段的类型已经存在于 components
		s := d.newSchema(struct {
			Leaf schemaLeaf `json:"leaf"`
			schemaBase
		}{})
		a.Nil(s.Ref).
			Equal(keys(s), []string{"id", "leaf"}).
			Equal(s.Properties["leaf"].Ref.Ref, prefix+"schemaLeaf")
	}

	// 匿名字段的类型已经存在于 components
	d := New(newServer(a), web.Phrase("desc"))
	d.newSchema(schemaBase{}).addToComponents(d.components)
	s := d.newSchema(schemaNode{})
	a.Equal(s.Ref.Ref, prefix+"schemaNode").
		Equal(keys(s), []string{"children", "id", "name", "parent"})

	// 匿名字段循环嵌套
	a.Equal(keys(d.newSchema(schemaEmbedSelf{})), []string{"X"}).
		Equal(keys(d.newSchema(schemaEmbedA{})), []string{"A", "B"}).
		Equal(keys(d.newSchema(schemaEmbedB{})), []string{"A", "B"})

	// 不同的匿名字段包含相同的匿名字段，不属于循环嵌套
	a.Equal(keys(d.newSchema(struct {
		schemaEmbedLeft
		schemaEmbedRight
	}{})), []string{"L", "R", "id"})

	// 元素为自身的 map
	s = d.newSchema(schemaTree{})
	a.Equal(s.Type, TypeObject).NotNil(s.AdditionalProperties.Ref)
}

func TestSchema_isBasicType(t *testing.T) {
	a := assert.New(t, false)

	s := NewSchema(5, nil, nil)
	a.True(s.isBasicType())

	s = NewSchema(object{}, nil, nil)
	a.False(s.isBasicType())

	s = NewSchema([]string{}, nil, nil)
	a.True(s.isBasicType())

	// 数组缺少 Items 定义时不应 panic，且不属于基本类型。
	s = &Schema{Type: TypeArray}
	a.False(s.isBasicType())

	// 嵌套数组同样适用。
	s = &Schema{Type: TypeArray, Items: &Schema{Type: TypeArray}}
	a.False(s.isBasicType())

	var nilSchema *Schema
	a.False(nilSchema.isBasicType())
}
