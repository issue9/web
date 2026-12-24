// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

package app

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/issue9/cmdopt"
	"github.com/kardianos/service"
	"golang.org/x/text/message"

	"github.com/issue9/web"
	"github.com/issue9/web/locales"
	"github.com/issue9/web/server"
	"github.com/issue9/web/server/config"
)

const (
	cmdVersion    = web.StringPhrase("cmd.version")
	cmdTestSyntax = web.StringPhrase("cmd.test_syntax")
	cmdUsage      = web.StringPhrase("cmd.usage")

	cmdDaemon      = web.StringPhrase("cmd.daemon")
	cmdDaemonUsage = web.StringPhrase("cmd.daemon_usage")

	cmdServe      = web.StringPhrase("cmd.serve")
	cmdServeUsage = web.StringPhrase("cmd.serve_usage")

	cmdHelp      = web.StringPhrase("cmd.help")
	cmdHelpUsage = web.StringPhrase("cmd.help_usage")
)

type CLIOption func(*cliOptions)

type cliOptions struct {
	commands                  []*cmdopt.Command
	version                   string
	output                    io.Writer
	configDir, configFilename string
	printer                   *message.Printer
	shutdownTimeout           time.Duration
	errorHandling             flag.ErrorHandling

	daemonConfig *DaemonConfig
	daemon       *service.Config
}

// WithCommand 指 定额外的子命令
//
// 多次调用此方法会依次叠加。
//
// NOTE: 子命令名称不能是 daemon、help 和 serve
func WithCommand(cmd ...*cmdopt.Command) CLIOption {
	return func(o *cliOptions) { o.commands = append(o.commands, cmd...) }
}

// WithConfig 指定构建配置对象的参数
//
// dir 配置文件所在的目录，具体参数说明可参考 [config.Load] 中 configDir 参数的说明。
// filename 配置文件的文件名，具体参数说明可参考 [config.Load] 中 filename 参数的说明。
func WithConfig(dir, filename string) CLIOption {
	return func(o *cliOptions) {
		o.configDir = dir
		o.configFilename = filename
	}
}

// WithVersion 指定程序版本
//
// 如果为空，则会尝试调用 [GetVersion] 获得相关的值。
func WithVersion(v string) CLIOption { return func(o *cliOptions) { o.version = v } }

// WithOutput 命令行输出信息的通道
//
// 如果未指定则使用 [os.Stdout]。
func WithOutput(out io.Writer) CLIOption { return func(o *cliOptions) { o.output = out } }

// WithPrinter 指定本地化的打印对象
//
// 若为空，则以 `config.NewPrinter("*.yaml", locales.Locales...)` 进行初始化。
//
// 若是自定义，至少需要保证以下几个字符串的翻译项：
//   - cmd.version
//   - cmd.help
//   - cmd.help_usage
//   - can not be empty
//   - cmd.test_syntax
//   - cmd.usage
//   - cmd.daemon
//   - cmd.daemon_usage
//   - cmd.serve
//   - cmd.serve_usage
//   - daemon status %s
//   - syntax OK
//   - invalid daemon control action: %s
//   - command %s not found
//   - [DaemonConfig.DisplayName]
//   - [DaemonConfig.Description]
//
// NOTE: 此设置仅影响命令行的本地化，[web.Server] 的本地化由其自身管理。
func WithPrinter(p *message.Printer) CLIOption { return func(o *cliOptions) { o.printer = p } }

// WithShutdownTimeout 每次关闭服务操作的等待时间
func WithShutdownTimeout(t time.Duration) CLIOption {
	return func(o *cliOptions) { o.shutdownTimeout = t }
}

// 在命令行解析出错时的处理方式
//
// 默认值为 [flag.ContinueOnError]。
func WithErrorHanding(e flag.ErrorHandling) CLIOption {
	return func(o *cliOptions) { o.errorHandling = e }
}

// 守护进程的设置项
//
// 如果该值不为 nil，将会注册 daemon 子命令，提供用以将当前应用转换为守护进程的相关操作。
func WithDaemon(d *DaemonConfig) CLIOption { return func(o *cliOptions) { o.daemonConfig = d } }

type cli[T comparable] struct {
	App
	exec func([]string) error
}

// NewCLI 提供一种简单的命令行生成方式
//
// 生成的命令行带以下参数和子命令：
//   - -v 显示版本号；
//   - -t 测试配置文件的语法是否正确；
//   - help 帮助子命令；
//   - daemon 守护进程子命令；
//   - serve 启动服务子命令；
//
// T 表示的是配置文件中的用户自定义数据类型，可参考 [config.Load] 中有关 User 的说明。
//
// newServer 为初始化 [web.Server] 的方法，其原型为
//
//	func(id, version string,  user T, o...server.Option)
//
// o 和 user 为从配置文件加载的数据信息；
//
// 如果是 [cliOptions] 本身字段设置有问题会直接 panic。
func NewCLI[T comparable](
	id string,
	newServer func(string, string, T, ...server.Option) (*web.Server, error),
	o ...CLIOption,
) App {
	if id == "" {
		panic(locales.NewFieldError("ID", locales.CanNotBeEmpty))
	}

	if newServer == nil {
		panic(locales.NewFieldError("newServer", locales.CanNotBeEmpty))
	}

	opts := &cliOptions{
		commands:        []*cmdopt.Command{},
		version:         GetVersion(""),
		output:          os.Stdout,
		configDir:       "",
		configFilename:  "",
		shutdownTimeout: 0,
		errorHandling:   flag.ContinueOnError,
	}
	for _, oo := range o {
		oo(opts)
	}

	if err := opts.sanitize(id); err != nil { // 字段值有问题，直接 panic。
		panic(localeError(err, opts.printer)) // NOTE: opts.printer 可能为空值
	}

	app := newApp(opts.shutdownTimeout, func() (*web.Server, error) {
		opt, user, err := config.Load[T](opts.configDir, opts.configFilename)
		if err != nil {
			return nil, web.NewStackError(err)
		}
		return newServer(id, opts.version, user, opt...)
	})

	return &cli[T]{
		App: app,
		exec: func(args []string) error {
			rootCmd := func(fs *flag.FlagSet) cmdopt.DoFunc {
				v := fs.Bool("v", false, cmdVersion.LocaleString(opts.printer))
				t := fs.Bool("t", false, cmdTestSyntax.LocaleString(opts.printer))

				return func(w io.Writer) error {
					if *v {
						_, err := fmt.Fprintln(opts.output, id, opts.version)
						return web.NewStackError(localeError(err, opts.printer))
					}

					if *t {
						_, _, err := config.Load[T](opts.configDir, opts.configFilename)
						if err != nil {
							var msg string
							if le, ok := err.(web.LocaleStringer); ok { // 对错误信息进行本地化转换
								msg = le.LocaleString(opts.printer)
							} else {
								msg = err.Error()
							}

							fmt.Fprintln(opts.output, msg)
						} else {
							fmt.Fprintln(opts.output, web.StringPhrase("syntax OK").LocaleString(opts.printer))
						}
						return nil
					}

					fs.Usage()
					return nil
				}
			}

			opt := cmdopt.New(
				cmdopt.WithName(id),
				cmdopt.WithVersion(opts.version),
				cmdopt.WithOutput(opts.output),
				cmdopt.WithErrorHandling(opts.errorHandling),
				cmdopt.WithUsage(cmdUsage.LocaleString(opts.printer)),
				cmdopt.WithCommand(rootCmd),
				cmdopt.WithNotFound(func(_ *cmdopt.CmdOpt, s string, _ []string) string {
					return web.Phrase("command %s not found", s).LocaleString(opts.printer)
				}, 0.5),
			)

			// help 子命令
			cmdopt.Help(opt, "help", cmdHelp.LocaleString(opts.printer), cmdHelpUsage.LocaleString(opts.printer))

			// daemon 子命令
			if opts.daemon != nil {
				opt.New("daemon", cmdDaemon.LocaleString(opts.printer), cmdDaemonUsage.LocaleString(opts.printer), func(fs *flag.FlagSet) cmdopt.DoFunc {
					return func(w io.Writer) error {
						a := "status"
						if fs.NArg() > 0 {
							a = fs.Arg(0)
						}

						status, err := app.runDaemon(a, opts.daemon)
						if err == nil {
							_, err = fmt.Fprintln(w, web.Phrase("daemon status %s", statusString(status)).LocaleString(opts.printer))
						}
						return err
					}
				})
			}

			// serve 启动 web 服务
			opt.New("serve", cmdServe.LocaleString(opts.printer), cmdServeUsage.LocaleString(opts.printer), func(fs *flag.FlagSet) cmdopt.DoFunc {
				return func(w io.Writer) error { return localeError(app.Exec(), opts.printer) }
			})

			opt.NewCommand(opts.commands...)

			return opt.Exec(args[1:])
		},
	}
}

func (cmd *cli[T]) Exec() error { return cmd.exec(os.Args) }

func (o *cliOptions) sanitize(id string) error {
	if o.printer == nil {
		p, err := config.NewPrinter("*.yaml", locales.Locales...)
		if err != nil {
			return err
		}
		o.printer = p
	}

	if o.version == "" {
		o.version = GetVersion("")
		if o.version == "" {
			return locales.NewFieldError("Version", locales.CanNotBeEmpty)
		}
	}

	if o.configDir == "" {
		o.configDir = server.DefaultConfigDir
	}

	if o.output == nil {
		o.output = os.Stdout
	}

	if o.errorHandling == 0 {
		o.errorHandling = flag.ContinueOnError
	}

	if o.daemonConfig != nil {
		o.daemon = o.daemonConfig.toServiceConfig(id, o.printer)
	}

	return nil
}

func localeError(err error, p *message.Printer) error {
	if err != nil && p != nil {
		if le, ok := err.(web.LocaleStringer); ok { // 对错误信息进行本地化转换
			return errors.New(le.LocaleString(p))
		}
	}
	return err
}
