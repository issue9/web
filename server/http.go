// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package server

import "github.com/issue9/web"

// NewHTTP 新建 HTTP 服务
//
// id 应用的 ID；o 初始化应用的额外参数；
func NewHTTP(id string, o ...Option) (*web.Server, error) {
	opt, err := sanitizeOptions(o...)
	if err != nil {
		return nil, newParamError("o", err)
	}
	return opt.newServer(id), nil
}
