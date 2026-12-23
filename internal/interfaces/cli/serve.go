package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

// newServeCmd 构造 serve 子命令：启动 HTTP API 与前端静态资源托管。
func newServeCmd(d *Deps) *cobra.Command {
	var listen, staticDir string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "启动 Web 控制台与 HTTP API",
		Long: "启动 HTTP API 并托管前端静态资源：磁盘 static_dir 存在时优先读磁盘，\n" +
			"缺失时回退编译期内嵌资源（单文件部署）；可用 --static-dir 显式指定磁盘目录。\n" +
			"首次启动需提供控制台管理员账号：设置环境变量 DBDLP_ADMIN_USER 与 DBDLP_ADMIN_PASSWORD，\n" +
			"账号不存在时自动创建（已存在则不覆盖口令）。",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if d.HTTPServer == nil {
				return fmt.Errorf("HTTP API 未装配，无法启动服务")
			}
			addr := listen
			if addr == "" {
				addr = d.Listen
			}
			if addr == "" {
				return fmt.Errorf("监听地址不能为空")
			}
			static := staticDir
			if static == "" {
				static = d.StaticDir
			}
			// 命令行显式指定的静态目录覆盖装配值；仅打印不生效属误导，须真正下发。
			if staticDir != "" {
				if setter, ok := d.HTTPServer.(interface{ SetStaticDir(string) }); ok {
					setter.SetStaticDir(staticDir)
				}
			}

			srv := &http.Server{
				Addr:              addr,
				Handler:           d.HTTPServer,
				ReadHeaderTimeout: 10 * time.Second,
				ReadTimeout:       60 * time.Second,
				WriteTimeout:      120 * time.Second,
				IdleTimeout:       120 * time.Second,
			}

			// 监听端口：默认 127.0.0.1 时同时监听 IPv6 回环 ::1。
			// 浏览器访问 http://localhost:8080 会优先解析到 ::1，若只有 IPv4 监听，
			// IPv6 连接被拒绝后需等待约 2 秒才回退 IPv4，表现为接口与报告下载明显变慢。
			ln, lerr := net.Listen("tcp", addr)
			if lerr != nil {
				return fmt.Errorf("监听 %s 失败：%w", addr, lerr)
			}
			listeners := []net.Listener{ln}
			if host, port, splitErr := net.SplitHostPort(addr); splitErr == nil && (host == "127.0.0.1" || host == "0.0.0.0") {
				if ln6, err6 := net.Listen("tcp", net.JoinHostPort("::1", port)); err6 == nil {
					listeners = append(listeners, ln6)
				}
			}

			// 优雅停机：收到 SIGINT/SIGTERM 后先停止收新请求，再等在途请求结束。
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			errCh := make(chan error, len(listeners))
			for _, one := range listeners {
				go func(l net.Listener) {
					if err := srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
						errCh <- err
						return
					}
					errCh <- nil
				}(one)
			}
			cmd.Printf("控制台已启动：http://%s\n", addr)
			if len(listeners) > 1 {
				if _, port, splitErr := net.SplitHostPort(addr); splitErr == nil {
					cmd.Printf("同时监听：http://%s\n", net.JoinHostPort("::1", port))
				}
			}
			if static != "" {
				cmd.Printf("静态资源目录：%s\n", static)
			} else if d.StaticEmbedded {
				cmd.Printf("静态资源：内嵌（单文件模式，可用 --static-dir 指向磁盘目录覆盖）\n")
			}

			select {
			case err := <-errCh:
				return err
			case <-ctx.Done():
				cmd.Println("收到停机信号，开始优雅停机……")
				shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				if err := srv.Shutdown(shutdownCtx); err != nil {
					return fmt.Errorf("优雅停机失败：%w", err)
				}
				cmd.Println("服务已停止")
				return nil
			}
		},
	}
	cmd.Flags().StringVar(&listen, "listen", "", "HTTP 监听地址（默认取 dbdlp.toml 的 [web].listen）")
	cmd.Flags().StringVar(&staticDir, "static-dir", "", "前端静态资源目录（默认取 dbdlp.toml 的 [web].static_dir）")
	return cmd
}
