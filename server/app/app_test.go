// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package app

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/issue9/assert/v6"
	"github.com/issue9/localeutil"
	"github.com/kardianos/service"
	"golang.org/x/text/language"
	"golang.org/x/text/message/catalog"

	"github.com/issue9/web"
	"github.com/issue9/web/server"
)

var (
	_ service.Interface = &app{}
	_ App               = &app{}
)

func TestStatusString(t *testing.T) {
	a := assert.New(t, false)

	a.Equal(statusString(service.StatusRunning), "running").
		Equal(statusString(service.StatusStopped), "stopped").
		Equal(statusString(service.StatusUnknown), "unknown").
		Equal(statusString(10), "unknown")
}

func TestDaemonConfig_toServiceConfig(t *testing.T) {
	a := assert.New(t, false)

	d := &DaemonConfig{
		DisplayName: web.Phrase("displayName"),
		Description: web.Phrase("desc"),
		UserName:    "username",
	}

	p := localeutil.NewPrinter(catalog.NewBuilder(), language.SimplifiedChinese)
	s := d.toServiceConfig("id", p)
	a.NotNil(s).
		Equal(s.DisplayName, "displayName").
		Equal(s.Description, "desc").
		Equal(s.Name, "id")
}

// testStartup 不绑定真实端口的启动器，Serve 阻塞直到 Server.Close 取消其上下文。
type testStartup struct {
	startedOnce sync.Once
	started     chan struct{}
}

func (s *testStartup) Init(http.Handler)           {}
func (s *testStartup) Close(context.Context) error { return nil }
func (s *testStartup) Serve(srv *web.Server) error {
	s.startedOnce.Do(func() { close(s.started) })
	<-srv.Done()
	return http.ErrServerClosed
}
func newTestStartup() *testStartup { return &testStartup{started: make(chan struct{})} }

// Exec 尚未运行时调用 Restart 不应阻塞或 panic，也不应构建新服务。
func TestApp_RestartBeforeExec(t *testing.T) {
	a := assert.New(t, false)
	var calls atomic.Int32
	app := newApp(0, func() (*web.Server, error) {
		calls.Add(1)
		return server.NewHTTP("test", server.WithStartup(newTestStartup()))
	})

	done := make(chan struct{})
	go func() {
		app.Restart()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Exec 未运行时 Restart 阻塞")
	}
	a.Equal(calls.Load(), int32(0)).False(app.restart.Load())
}

// newServer 失败时 Restart 不应设置重启标记，也不应中止旧服务。
func TestApp_RestartNewServerError(t *testing.T) {
	a := assert.New(t, false)
	startup := newTestStartup()
	var fail atomic.Bool
	app := newApp(0, func() (*web.Server, error) {
		if fail.Load() {
			return nil, errors.New("new server failed")
		}
		return server.NewHTTP("test", server.WithStartup(startup))
	})

	execDone := make(chan error, 1)
	go func() { execDone <- app.Exec() }()
	<-startup.started
	old := app.getServer()

	fail.Store(true)
	done := make(chan struct{})
	go func() {
		app.Restart()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("newServer 失败时 Restart 阻塞")
	}
	a.False(app.restart.Load()).Same(app.getServer(), old)

	old.Close(0)
	a.ErrorIs(<-execDone, http.ErrServerClosed)
}

// Exec 已退出后调用 Restart 不应永久阻塞
func TestApp_RestartAfterExec(t *testing.T) {
	a := assert.New(t, false)
	startup := newTestStartup()
	app := newApp(0, func() (*web.Server, error) {
		return server.NewHTTP("test", server.WithStartup(startup))
	})

	execDone := make(chan error, 1)
	go func() { execDone <- app.Exec() }()
	<-startup.started
	app.getServer().Close(0)
	a.ErrorIs(<-execDone, http.ErrServerClosed)

	done := make(chan struct{})
	go func() {
		app.Restart()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Exec 已退出时 Restart 阻塞")
	}
	a.False(app.restart.Load())
}
