// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import (
	"github.com/issue9/web"
	"github.com/issue9/web/selector"
	"github.com/issue9/web/server/registry"
)

type serviceStartup struct {
	web.Startup
	registry registry.Registry
	peer     selector.Peer
}

// NewService 声明微服务节点
//
// [options.Registry] 和 [options.Peer] 不能为空。
func NewService(id, version string, o ...Option) (*web.Server, error) {
	opt, err := sanitizeOptions(typeService, o...)
	if err != nil {
		return nil, newParamError("o", err)
	}

	opt.startup = &serviceStartup{
		registry: opt.registry,
		peer:     opt.peer,
		Startup:  opt.startup,
	}

	return opt.newServer(id, version), nil
}

func (startup *serviceStartup) Serve(s *web.Server) error {
	dreg, err := startup.registry.Register(s.ID(), startup.peer)
	if err != nil {
		return err
	}
	s.OnClose(func() error { return dreg() })

	return startup.Startup.Serve(s)
}
