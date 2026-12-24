// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import "github.com/issue9/web"

// NewHTTP 新建 HTTP 服务
//
// id 应用的 ID；
// version 应用的版本号；
// o 初始化应用的额外参数；
func NewHTTP(id, version string, o ...Option) (*web.Server, error) {
	opt, err := sanitizeOptions(typeHTTP, o...)
	if err != nil {
		return nil, newParamError("o", err)
	}

	return opt.newServer(id, version), nil
}
