// SPDX-FileCopyrightText: 2025-2026 caixw
//
// SPDX-License-Identifier: MIT

// Package codectest 提供了用于测试 [web.Codec] 的函数
package codectest

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/issue9/cache/drivers/memory"
	"github.com/issue9/config"
	"github.com/issue9/logs/v8"
	"github.com/issue9/logs/v8/handlers"
	"github.com/issue9/mux/v10/header"
	"github.com/issue9/mux/v10/types"
	"golang.org/x/text/language"

	"github.com/issue9/web"
	"github.com/issue9/web/startuptest"
)

var inst = &web.Problem{
	Type:     "https://example.com/probs/test",
	Title:    "test",
	Status:   200,
	Detail:   "test",
	Instance: "instance",
}

func Test(a *assert.Assertion, codec web.Codec) {
	ts := startuptest.NewTestServerStartup(a)
	conf, err := config.Dir(nil, "./")
	a.NotError(err).NotNil(conf)

	log := logs.New(handlers.NewNop())
	unique := func() string { return "" }
	cc := memory.New()
	nego := web.NewNegotiation(language.SimplifiedChinese, conf)
	s := web.NewServer("test", "1.0.0", ts, time.Local, log, unique, cc, nego, header.XRequestID, nil)
	a.NotNil(s)

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/path", nil)
	ctx := s.NewContext(w, r, types.NewRoute())

	data, err := codec.Marshal(ctx, inst)
	a.NotError(err).NotNil(data)

	inst2 := &web.Problem{}
	a.NotError(codec.Unmarshal(bytes.NewBuffer(data), inst2))
	a.Equal(inst, inst2)
}
