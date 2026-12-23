package httpapi

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// 本文件实现静态资源同端口托管：/api/v1/* 优先，未知路径回落到 index.html（SPA）。
// 资源来源两级：磁盘 static_dir 存在时优先（便于不重编译更新前端），缺失时回退 go:embed 内嵌资源。

// SetStaticDir 更新前端静态资源目录；serve 命令行参数覆盖配置值时调用。
func (s *Server) SetStaticDir(dir string) {
	if dir == "" {
		return
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	s.staticDir = dir
}

// handleStatic 静态资源处理；磁盘目录与内嵌资源均不可用时统一返回 404。
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if s.staticExists() {
		s.serveDiskStatic(w, r)
		return
	}
	if s.embeddedFS != nil {
		s.serveEmbeddedStatic(w, r)
		return
	}
	http.NotFound(w, r)
}

// serveDiskStatic 服务磁盘静态目录（原目录模式行为不变）。
func (s *Server) serveDiskStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeAPIError(w, errNotFound("请求的资源不存在"))
		return
	}
	rel := strings.TrimPrefix(filepath.ToSlash(r.URL.Path), "/")
	if rel == "" {
		rel = "index.html"
	}
	target, ok := s.safeStaticPath(rel)
	if !ok {
		http.NotFound(w, r)
		return
	}
	info, err := os.Stat(target)
	if err != nil {
		// 动态路由（如 /tasks/<id>/）静态导出时只能预生成占位页，映射到占位页交由前端解析真实 id；
		// 否则会错误回落到首页 index.html（渲染成总览工作台）。
		if placeholder := dynamicPagePlaceholder(rel); placeholder != "" {
			if p, ok := s.safeStaticPath(placeholder); ok {
				if st, serr := os.Stat(p); serr == nil && !st.IsDir() {
					http.ServeFile(w, r, p)
					return
				}
			}
		}
		// SPA 回落：未知路径交由前端路由处理
		s.serveIndex(w, r)
		return
	}
	if info.IsDir() {
		index := filepath.Join(target, "index.html")
		if _, err := os.Stat(index); err != nil {
			s.serveIndex(w, r)
			return
		}
		http.ServeFile(w, r, index)
		return
	}
	http.ServeFile(w, r, target)
}

// serveIndex 输出 SPA 入口文件；入口不存在时返回 404。
func (s *Server) serveIndex(w http.ResponseWriter, r *http.Request) {
	index := filepath.Join(s.staticDir, "index.html")
	if _, err := os.Stat(index); err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, index)
}

// dynamicPagePlaceholder 将静态导出无法预生成的动态路由映射到构建期占位页（sample），
// 浏览器地址保留真实 id，由前端 useParams 解析。
func dynamicPagePlaceholder(rel string) string {
	segs := strings.Split(strings.Trim(strings.TrimPrefix(rel, "/"), "/"), "/")
	if len(segs) == 2 && segs[1] != "" && segs[1] != "sample" {
		switch segs[0] {
		case "tasks", "findings", "reports":
			return path.Join(segs[0], "sample", "index.html")
		}
	}
	if len(segs) == 3 && segs[0] == "datasources" && segs[1] != "" && segs[1] != "sample" && segs[2] == "edit" {
		return "datasources/sample/edit/index.html"
	}
	return ""
}

// safeStaticPath 解析静态资源路径，阻断目录穿越；越界返回 false。
func (s *Server) safeStaticPath(rel string) (string, bool) {
	cleaned := filepath.Clean(filepath.FromSlash(rel))
	if cleaned == "." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) || cleaned == ".." {
		return "", false
	}
	target := filepath.Join(s.staticDir, cleaned)
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", false
	}
	root := s.staticDir
	if abs != root && !strings.HasPrefix(abs, root+string(filepath.Separator)) {
		return "", false
	}
	return abs, true
}

// serveEmbeddedStatic 服务内嵌静态资源（单文件模式）；目录或未知路径回落 index.html（SPA）。
func (s *Server) serveEmbeddedStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeAPIError(w, errNotFound("请求的资源不存在"))
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	name = strings.TrimSuffix(name, "/")
	if name == "" {
		name = "index.html"
	}
	if !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	if info, err := fs.Stat(s.embeddedFS, name); err == nil && !info.IsDir() {
		http.ServeFileFS(w, r, s.embeddedFS, name)
		return
	}
	// 请求命中目录（如 /login/）时优先取目录内 index.html
	if idx := path.Join(name, "index.html"); idx != name {
		if _, err := fs.Stat(s.embeddedFS, idx); err == nil {
			http.ServeFileFS(w, r, s.embeddedFS, idx)
			return
		}
	}
	// 动态路由占位页：/tasks/<id>/、/findings/<id>/、/reports/<id>/、/datasources/<id>/edit/
	if placeholder := dynamicPagePlaceholder(name); placeholder != "" {
		if _, err := fs.Stat(s.embeddedFS, placeholder); err == nil {
			http.ServeFileFS(w, r, s.embeddedFS, placeholder)
			return
		}
	}
	// SPA 回落：未知路径交由前端路由处理
	if _, err := fs.Stat(s.embeddedFS, "index.html"); err == nil {
		http.ServeFileFS(w, r, s.embeddedFS, "index.html")
		return
	}
	http.NotFound(w, r)
}
