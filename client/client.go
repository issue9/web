// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

// Package client 提供用于访问由 [github.com/issue9/web.Server] 提供服务的客户端
package client

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/issue9/localeutil"
	"github.com/issue9/mux/v10/header"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/language"
	"golang.org/x/text/transform"

	"github.com/issue9/web/internal/qheader"
	"github.com/issue9/web/negotiation"
	"github.com/issue9/web/problems"
	"github.com/issue9/web/selector"
)

type MediaType = negotiation.MediaType[Context]

type Codec = negotiation.Codec[Context]

// Context 作为 [negotiation.Negotiation] 泛型实参的空上下文
//
// 客户端的 [negotiation.Codec.Marshal] 无法使用服务端的 [web.Context]，
// 因此可以用当前类型实例化 [negotiation.Negotiation]。
type Context struct{}

// Negotiation 为 [Client] 提供内容协商信息的接口
//
// [negotiation.Negotiation] 对任意 T 均实现本接口，因此服务端可以直接将其 [Server.Negotiation] 传给 [NewClient]。
type Negotiation interface {
	ContentEncoding(name string, r io.Reader) (io.ReadCloser, error)
	Language() language.Tag
	AcceptEncodingHeader() string
	AcceptLanguageHeader() string
}

func mediaTypeAccept(mt *MediaType) string {
	if mt.ProblemName() != mt.Name() && mt.ProblemName() != "" {
		return mt.Name() + "," + mt.ProblemName()
	}
	return mt.Name()
}

// Client 用于访问由 [github.com/issue9/web.Server] 提供服务的客户端
//
// NOTE: 远程如果不是 [github.com/issue9/web.Server] 实现的服务，可能无法正确处理返回对象。
type Client struct {
	// NOTE: 如果走先 OPTIONS 协商双方的媒体类型，再真实地调用接口，
	// 对于 PATCH 等请求，还需要考虑服务端的 Accept-Patch 等报头的影响，
	// 提交的对象根据 Accept-Patch 的不同可能需要不同的数据类型。
	// 最终可能还需要一个类似 [Context] 的类型来管理 OPTIONS 的返回和数据的提交。

	client       *http.Client
	nego         Negotiation
	selector     selector.Selector
	requestIDKey string
	requestIDGen func() string
	mediaType    *MediaType
}

// NewClient 创建 [Client] 实例
//
// c 如果为空，表示采用 `&http.Client{}` 作为默认值；
// reqIDKey 表示 x-request-id 的报头名称，如果为空则表示不需要；
// reqIDGen 表示生成 x-request-id 值的方法；
// mt 指定提交和解析数据的媒体类型，其 Codec 必须能接受 [Context] 作为上下文参数。
func NewClient(
	c *http.Client, nego Negotiation, s selector.Selector, mt *MediaType, reqIDKey string, reqIDGen func() string,
) *Client {
	if c == nil {
		c = &http.Client{}
	}
	if nego == nil {
		panic("参数 nego 不能为 nil")
	}
	if s == nil {
		panic("参数 s 不能为 nil")
	}
	if mt == nil {
		panic("参数 mt 不能为 nil")
	}
	if reqIDKey != "" && reqIDGen == nil {
		panic("当前 requestIDKey 不为空时 requestIDGen 也不能为空")
	}

	return &Client{
		client:       c,
		nego:         nego,
		selector:     s,
		requestIDKey: reqIDKey,
		requestIDGen: reqIDGen,
		mediaType:    mt,
	}
}

func (c *Client) Get[R any, E any](ctx context.Context, path string) (*R, *Problem[E], error) {
	return c.Do[R, E](ctx, http.MethodGet, path, nil)
}

func (c *Client) Delete[R any, E any](ctx context.Context, path string) (*R, *Problem[E], error) {
	return c.Do[R, E](ctx, http.MethodDelete, path, nil)
}

func (c *Client) Post[R any, E any](ctx context.Context, path string, body any) (*R, *Problem[E], error) {
	return c.Do[R, E](ctx, http.MethodPost, path, body)
}

func (c *Client) Put[R any, E any](ctx context.Context, path string, body any) (*R, *Problem[E], error) {
	return c.Do[R, E](ctx, http.MethodPut, path, body)
}

func (c *Client) Patch[R any, E any](ctx context.Context, path string, body any) (*R, *Problem[E], error) {
	return c.Do[R, E](ctx, http.MethodPatch, path, body)
}

// Do 开始新的请求
//
// ctx 用于控制当前请求的取消与超时；
// body 为提交的对象，最终是由初始化参数的 marshal 进行编码；
func (c *Client) Do[R any, E any](ctx context.Context, method, path string, body any) (*R, *Problem[E], error) {
	req, err := c.NewRequest(ctx, method, path, body)
	if err != nil {
		return nil, nil, err
	}
	rsp, err := c.Client().Do(req)
	if err != nil {
		return nil, nil, err
	}

	defer rsp.Body.Close() // ignore error

	return c.ParseResponse[R, E](rsp)
}

// ParseResponse 从 [http.Response] 解析并获取返回对象
//
// R 表示正常解析之后返回的类型，该值不能为指针类型；
// E 表示出错时返回的 Problem.Extensions 的类型，大部分情况该值为 any 即可；
func (c *Client) ParseResponse[R any, E any](rsp *http.Response) (r *R, p *Problem[E], err error) {
	if rsp.Body == nil || rsp.ContentLength == 0 {
		if problems.IsProblem(rsp.StatusCode) {
			return nil, &Problem[E]{Status: rsp.StatusCode}, nil
		}
		return nil, nil, nil
	}

	// ContentLength == -1 表示长度未知（如 chunked），需先窥探是否真有内容，
	// 避免空 body 触发解码器的 EOF 错误，也避免有内容的响应被整体丢弃。
	br := bufio.NewReader(rsp.Body)
	_, err = br.Peek(1)
	if errors.Is(err, io.EOF) {
		if problems.IsProblem(rsp.StatusCode) {
			return nil, &Problem[E]{Status: rsp.StatusCode}, nil
		}
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}

	var reader io.Reader = br
	encName := rsp.Header.Get(header.ContentEncoding)
	encodingReader, err := c.nego.ContentEncoding(encName, reader)
	if err != nil {
		return nil, nil, err
	}
	reader = encodingReader

	defer func() {
		// rsp.Body 由传入方负责关闭。需要注意后续代码对于 err 的赋值方式，是否是覆盖。
		err = errors.Join(err, encodingReader.Close())
	}()

	var inputCharset encoding.Encoding
	if h := rsp.Header.Get(header.ContentType); h != "" {
		mt, charset := qheader.ParseWithParam(h, "charset")
		mt = strings.TrimSpace(mt)
		if mt != c.mediaType.Name() && mt != c.mediaType.ProblemName() {
			err = localeutil.Error("the server returns an unmatched content-type %s", mt)
			return
		}
		if charset != "" && charset != header.UTF8 {
			inputCharset, err = htmlindex.Get(charset)
			if err != nil {
				return nil, nil, err
			}
		}
	} else {
		err = localeutil.Error("the server miss content-type header")
		return
	}

	if !qheader.CharsetIsNop(inputCharset) {
		reader = transform.NewReader(reader, inputCharset.NewDecoder())
	}

	if problems.IsProblem(rsp.StatusCode) {
		p = &Problem[E]{}
		if err = c.mediaType.Unmarshal(reader, p); err != nil {
			return
		}
		return nil, p, nil
	}

	var resp R
	if err = c.mediaType.Unmarshal(reader, &resp); err != nil {
		return
	}
	return &resp, nil, nil
}

// NewRequest 生成 [http.Request]
//
// ctx 用于控制当前请求的取消与超时，为空时采用 [context.Background]；
// body 为需要提交的对象；
func (c *Client) NewRequest(ctx context.Context, method, path string, body any) (req *http.Request, err error) {
	if ctx == nil {
		ctx = context.Background()
	}

	var data []byte
	if body != nil {
		if data, err = c.mediaType.Marshal(Context{}, body); err != nil {
			return nil, err
		}
	}

	if path, err = c.URL(path); err != nil {
		return nil, err
	}

	bodyIsEmpty := false
	var r *http.Request
	if len(data) == 0 {
		bodyIsEmpty = true
		r, err = http.NewRequestWithContext(ctx, method, path, nil)
	} else {
		r, err = http.NewRequestWithContext(ctx, method, path, bytes.NewBuffer(data))
	}
	if err != nil {
		return nil, err
	}

	if !bodyIsEmpty {
		r.Header.Set(header.ContentType, qheader.BuildContentType(c.mediaType.Name(), header.UTF8))
		r.Header.Set(header.ContentLanguage, c.nego.Language().String())
		// 提交的内容始终不压缩，所以就不提交 content-encoding 报头了。
	}

	acceptEncoding := c.nego.AcceptEncodingHeader()
	if acceptEncoding == "" { // 无压缩器时明确声明不压缩，避免服务端将空报头当作 * 返回压缩内容
		acceptEncoding = header.Identity
	}

	r.Header.Set(header.Accept, mediaTypeAccept(c.mediaType))
	r.Header.Set(header.AcceptEncoding, acceptEncoding)
	r.Header.Set(header.AcceptLanguage, c.nego.AcceptLanguageHeader())
	if c.requestIDKey != "" {
		r.Header.Set(c.requestIDKey, c.requestIDGen())
	}

	return r, nil
}

// URL 生成一条访问地址
//
// path 可以不以 / 开头，也可以为空；返回的地址始终保证节点与路径之间有一个 / 分隔。
func (c *Client) URL(path string) (string, error) {
	u, err := c.selector.Next()
	if err != nil {
		return "", err
	}
	u = strings.TrimRight(u, "/")
	if path != "" && path[0] != '/' && path[0] != '?' {
		path = "/" + path
	}
	return u + path, nil
}

func (c *Client) Client() *http.Client { return c.client }
