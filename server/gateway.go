// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import (
	"maps"
	"slices"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/server/registry"
)

type gatewayStartup struct {
	web.Startup
	registry registry.Registry
}

// NewGateway 声明微服务的网关
func NewGateway(id string, reg registry.Registry, mapper map[string]web.RouterMatcher, o ...Option) (*web.Server, error) {
	opt, err := sanitizeOptions(o...)
	if err != nil {
		return nil, newParamError("o", err)
	}

	if reg == nil {
		return nil, locales.NewFieldError("Registry", locales.CanNotBeEmpty)
	}
	if len(mapper) == 0 {
		return nil, locales.NewFieldError("Mapper", locales.CanNotBeEmpty)
	}

	gs := &gatewayStartup{
		registry: reg,
		Startup:  opt.startup,
	}

	opt.startup = gs
	gateway := opt.newServer(id)

	keys := slices.Collect(maps.Keys(mapper)) // TODO(go1.28): 改为标准库中的有序库
	slices.Sort(keys)
	for _, name := range keys {
		match := mapper[name]
		proxy := gs.registry.ReverseProxy(name, gateway)
		gateway.Routers().New(name, match).Any("{path}", func(ctx *web.Context) web.Responser {
			proxy.ServeHTTP(ctx, ctx.Request())
			return nil
		})
	}

	return gateway, nil
}
