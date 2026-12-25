// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package form

import (
	"net/url"
	"strings"
	"testing"

	"github.com/issue9/assert/v6"
)

var (
	_ Marshaler   = objectData
	_ Unmarshaler = objectData
)

var formString = "friend=Jess&friend=Sarah&friend=Zoe&name=Ava"

var objectData = &object{
	Name:   "Ava",
	Friend: []string{"Jess", "Sarah", "Zoe"},
}

type object struct {
	Name   string
	Friend []string
}

func (obj *object) MarshalForm() ([]byte, error) {
	vals := url.Values{}

	vals.Set("name", obj.Name)
	for _, v := range obj.Friend {
		vals.Add("friend", v)
	}

	return []byte(vals.Encode()), nil
}

func (obj *object) UnmarshalForm(data []byte) error {
	vals, err := url.ParseQuery(string(data))
	if err != nil {
		return err
	}

	obj.Name = vals.Get("name")
	obj.Friend = vals["friend"]

	return nil
}

func TestForm_Marshal(t *testing.T) {
	a := assert.New(t, false)
	f := New[any]()

	formObject := url.Values{}
	data, err := f.Marshal(nil, formObject)
	a.NotError(err)
	a.NotNil(data). // 非 nil
			Empty(data) // 但长度为 0

	formObject.Set("name", "Ava")
	formObject.Add("friend", "Jess")
	formObject.Add("friend", "Sarah")
	formObject.Add("friend", "Zoe")
	data, err = f.Marshal(nil, formObject)
	a.NotError(err).NotNil(data)
	a.Equal(string(data), formString)

	// 非 url.Values 类型
	data, err = f.Marshal(nil, &struct{}{})
	a.NotError(err).Empty(data)

	// Marshaler 类型
	data, err = f.Marshal(nil, objectData)
	a.NotError(err).
		Equal(string(data), formString)
}

func TestForm_Unmarshal(t *testing.T) {
	a := assert.New(t, false)
	f := New[any]()

	v := url.Values{}
	a.NotError(f.Unmarshal(strings.NewReader(""), v))
	a.Equal(len(v), 0)

	v = url.Values{}
	a.Error(f.Unmarshal(strings.NewReader("%"), v))

	a.NotError(f.Unmarshal(strings.NewReader(formString), &struct{}{}))

	v = url.Values{}
	a.NotError(f.Unmarshal(strings.NewReader(formString), v)).
		Equal(len(v), 2).
		Equal(v.Get("name"), "Ava").
		Equal(v.Get("friend"), "Jess").
		Equal(v["friend"], []string{"Jess", "Sarah", "Zoe"})

	// Unmarshaler 类型
	obj := &object{}
	a.NotError(f.Unmarshal(strings.NewReader(formString), obj)).Equal(obj, objectData)
}
