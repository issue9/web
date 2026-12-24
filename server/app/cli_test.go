// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package app

import (
	"bytes"
	"flag"
	"io"
	"os"
	"testing"

	"github.com/issue9/assert/v6"
	"github.com/issue9/cmdopt"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/server"
	"github.com/issue9/web/server/config"
)

var _ App = &cli[int]{}

func TestCLI(t *testing.T) {
	a := assert.New(t, false)
	const shutdownTimeout = 0
	p, err := config.NewPrinter("*.yaml", locales.Locales...)
	a.NotError(err).NotNil(p)

	buf := new(bytes.Buffer)
	var action string
	cmd := NewCLI("test", func(name, ver string, _ empty, opt ...server.Option) (*web.Server, error) {
		return server.NewHTTP(name, ver, opt...)
	},
		WithVersion("1.0.0"),
		WithConfig(".", "web.yaml"),
		WithShutdownTimeout(shutdownTimeout),
		WithOutput(buf),
		WithPrinter(p),
		WithCommand(&cmdopt.Command{
			Name: "install", Title: "title", Usage: "usage", Command: func(*flag.FlagSet) cmdopt.DoFunc {
				return func(io.Writer) error {
					action = "install"
					return nil
				}
			},
		}),
	)
	ocli := cmd.(*cli[empty])
	a.NotError(ocli.exec([]string{"app", "-v"})).Contains(buf.String(), "1.0.0")

	buf.Reset()
	a.NotError(ocli.exec([]string{"app", "install"})).Equal(action, "install")

	buf.Reset()
	msg := web.Phrase("syntax OK").LocaleString(p) + "\n"
	a.NotError(ocli.exec([]string{"app", "-t"})).Equal(buf.String(), msg)

	a.PanicString(func() {
		var newServer = func(name, ver string, _ empty, opt ...server.Option) (*web.Server, error) {
			return server.NewHTTP(name, ver, opt...)
		}
		NewCLI("", newServer)
	}, "ID")
}

func TestCLI_sanitize(t *testing.T) {
	a := assert.New(t, false)

	cmd := &cliOptions{
		version:        "1.1.1",
		configFilename: "web.yaml",
	}
	a.NotError(cmd.sanitize("app")).Equal(cmd.output, os.Stdout)
}
