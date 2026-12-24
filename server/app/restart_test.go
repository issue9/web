// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package app

import (
	"net/http"
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/issue9/assert/v6"

	"github.com/issue9/web"
	"github.com/issue9/web/server"
)

var (
	_ App = &app{}
	_ App = &cli[empty]{}
)

func TestSignalHUP(t *testing.T) {
	if runtime.GOOS == "windows" {
		return
	}

	newServer := func(name, ver string, _ empty, opt ...server.Option) (*web.Server, error) {
		return server.NewHTTP(name, ver, opt...)
	}

	a := assert.New(t, false)

	exit := make(chan struct{}, 10)
	c := NewCLI("test", newServer, WithVersion("1.0.0"), WithConfig(".", "web.yaml")).(*cli[empty])
	SignalHUP(c)

	go func() {
		a.ErrorIs(c.exec([]string{"app", "serve"}), http.ErrServerClosed)
		exit <- struct{}{}
	}()
	time.Sleep(2000 * time.Millisecond) // 等待 go func 启动完成
	a.NotNil(c.App).
		NotNil(c.App.(*app).getServer())

	p, err := os.FindProcess(os.Getpid())
	a.NotError(err).NotNil(p)

	// hup1
	t1 := c.App.(*app).getServer().Uptime()
	a.NotError(p.Signal(syscall.SIGHUP))
	time.Sleep(500 * time.Millisecond) // 此值要大于 CLI.ShutdownTimeout
	t2 := c.App.(*app).getServer().Uptime()
	a.True(t2.After(t1))

	// hup2
	a.NotError(p.Signal(syscall.SIGHUP))
	time.Sleep(500 * time.Millisecond) // 此值要大于 CLI.ShutdownTimeout
	t3 := c.App.(*app).getServer().Uptime()
	a.True(t3.After(t2))

	c.App.(*app).getServer().Close(0)
	<-exit
}
