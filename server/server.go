// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

// Package server 提供了初始化 [web.Server] 对象的各类方法
//
// 目前实现了三种类型的服务端：
//   - [NewHTTP] 构建普通的 HTTP 服务；
//   - [NewGateway] 构建微服务的网关服务；
//   - [NewService] 构建微服务；
package server

import "github.com/issue9/web"

func newParamError(arg string, err error) error {
	return web.NewError("param %[1]s has error: %[2]s", arg, err)
}
