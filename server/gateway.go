// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import (
	"github.com/issue9/web"
	"github.com/issue9/web/server/registry"
)

type gatewayStartup struct {
	web.Startup
	registry registry.Registry
}

// NewGateway 声明微服务的网关
//
// [options.Mapper] 和 [options.Peer] 不能为空。
func NewGateway(id, version string, o ...Option) (*web.Server, error) {
	opt, err := sanitizeOptions(typeGateway, o...)
	if err != nil {
		return nil, newParamError("o", err)
	}

	gs := &gatewayStartup{
		registry: opt.registry,
		Startup:  opt.startup,
	}

	opt.startup = gs
	gateway := opt.newServer(id, version)

	for name, match := range opt.mapper {
		proxy := gs.registry.ReverseProxy(name, gateway)
		gateway.Routers().New(name, match).Any("{path}", func(ctx *web.Context) web.Responser {
			proxy.ServeHTTP(ctx, ctx.Request())
			return nil
		})
	}

	return gateway, nil
}
