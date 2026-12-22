// Package web 内嵌前端静态资源（web/out，由 npm run build 静态导出产出）。
//
// 构建顺序约束：必须先完成前端构建再执行 go build，否则 embed 模式无文件可打包；
// 仓库内预置 web/out/.gitkeep 占位，保证全新检出后 go build ./... 可直接通过。
//
// 运行期优先级由装配层决定：磁盘上存在 [web].static_dir 目录时优先读磁盘
// （便于不重编译二进制即更新前端），目录缺失时回退本内嵌资源（单文件部署）。
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:out
var outFS embed.FS

// StaticFS 以 out 为根的前端静态资源文件系统。
// all: 前缀用于包含 _next 目录（Next.js 静态导出的默认产物目录名以 _ 开头）。
var StaticFS = mustSub()

func mustSub() fs.FS {
	sub, err := fs.Sub(outFS, "out")
	if err != nil {
		panic(err)
	}
	return sub
}
