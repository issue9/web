// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package web

import (
	"net/http"

	"github.com/issue9/web/client"
	"github.com/issue9/web/selector"
)

// NewClient 创建 [client.Client] 实例
//
// 具体说明可参考 [client.NewClient]
func NewClient(
	c *http.Client, nego client.Negotiation, s selector.Selector, mt *client.MediaType, reqIDKey string, reqIDGen func() string,
) *client.Client {
	return client.NewClient(c, nego, s, mt, reqIDKey, reqIDGen)
}

// NewClient 基于当前对象的相关字段创建 [client.Client] 对象
//
// 功能与 [client.NewClient] 相同，缺少的参数直接采用 [Server] 关联的字段。
// mt 的编解码器须使用 [client.Context] 作为上下文类型，例如 codecs.NewJSON[client.Context]()。
func (s *Server) NewClient(c *http.Client, sel selector.Selector, mt *client.MediaType) *client.Client {
	return client.NewClient(c, s.Negotiation(), sel, mt, s.requestIDKey, s.UniqueID)
}
