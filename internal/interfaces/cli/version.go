// version.go 版本信息：默认取 CHANGELOG 最新版本，构建时可由 ldflags 覆盖。
package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// Version CalVer 版本号（YYYY.MM.DD.MICRO），与 CHANGELOG 最新条目一致。
var Version = "2026.12.23.11"

// Semver 语义化版本标签，随 CalVer 一同发布。
var Semver = "0.8.10"

// Commit 构建提交哈希，构建时注入；未知时显示 unknown。
var Commit = "unknown"

// PrintVersion 输出版本信息。
func PrintVersion(w io.Writer) {
	fmt.Fprintf(w, "dbdlp 版本 %s (%s)\n", Version, Semver)
	if Commit != "unknown" {
		fmt.Fprintf(w, "构建提交：%s\n", Commit)
	}
}

// newVersionCmd 构造 version 子命令；不依赖任何装配服务。
func newVersionCmd(_ *Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "输出版本信息",
		Run: func(cmd *cobra.Command, _ []string) {
			PrintVersion(cmd.OutOrStdout())
		},
	}
}
