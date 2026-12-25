// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import (
	"github.com/issue9/web"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/selector"
	"github.com/issue9/web/server/registry"
)

type serviceStartup struct {
	web.Startup
	registry registry.Registry
	peer     selector.Peer
}

// NewService 声明微服务节点
func NewService(id string, reg registry.Registry, peer selector.Peer, o ...Option) (*web.Server, error) {
	opt, err := sanitizeOptions(o...)
	if err != nil {
		return nil, newParamError("o", err)
	}

	if reg == nil {
		return nil, locales.NewFieldError("Registry", locales.CanNotBeEmpty)
	}
	if peer == nil {
		return nil, locales.NewFieldError("Peer", locales.CanNotBeEmpty)
	}

	opt.startup = &serviceStartup{
		registry: reg,
		peer:     peer,
		Startup:  opt.startup,
	}

	return opt.newServer(id), nil
}

func (startup *serviceStartup) Serve(s *web.Server) error {
	dreg, err := startup.registry.Register(s.ID(), startup.peer)
	if err != nil {
		return err
	}
	s.OnClose(func() error { return dreg() })

	return startup.Startup.Serve(s)
}
