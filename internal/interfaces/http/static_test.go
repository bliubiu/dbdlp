package httpapi

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"dbdlp/internal/domain/port"
)

// 本文件覆盖静态资源同端口托管与 SPA 回落。

// newStaticEnv 构造带静态目录的测试环境。
func newStaticEnv(t *testing.T, staticDir string) *testEnv {
	t.Helper()
	env := newTestEnv(t)
	srv, err := newServer(Deps{
		Store:         env.store,
		Cipher:        env.cipher,
		SessionTTLMin: 60,
		StaticDir:     staticDir,
		ConfigEcho:    ConfigEcho{LogLevel: "INFO"},
	})
	if err != nil {
		t.Fatalf("构造 API 处理器失败：%v", err)
	}
	env.handler = srv.routes()
	env.server = srv
	return env
}

// TestStaticServingAndSPAFallback 校验静态目录存在时的首页、SPA 回落与 API 优先。
func TestStaticServingAndSPAFallback(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>dbdlp 控制台</html>"), 0o600); err != nil {
		t.Fatalf("写入首页失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "asset.txt"), []byte("静态资源"), 0o600); err != nil {
		t.Fatalf("写入静态文件失败：%v", err)
	}
	env := newStaticEnv(t, dir)

	// 首页
	res, body := doRequest(t, env.handler, http.MethodGet, "/", "", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("首页期望 HTTP 200，实际 %d", res.StatusCode)
	}
	if !strings.Contains(string(body), "dbdlp 控制台") {
		t.Fatalf("首页内容不符：%s", string(body))
	}

	// 静态资源
	res, body = doRequest(t, env.handler, http.MethodGet, "/asset.txt", "", nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "静态资源") {
		t.Fatalf("静态资源期望 200 且内容匹配，实际 %d：%s", res.StatusCode, string(body))
	}

	// SPA 回落：未知路径返回首页
	res, body = doRequest(t, env.handler, http.MethodGet, "/datasources/import", "", nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "dbdlp 控制台") {
		t.Fatalf("SPA 回落期望 200 且返回首页，实际 %d：%s", res.StatusCode, string(body))
	}

	// API 优先于静态资源
	token := env.login(t)
	res, body = doRequest(t, env.handler, http.MethodGet, "/api/v1/config", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("配置端点期望 HTTP 200，实际 %d", res.StatusCode)
	}
	resp := decodeResp(t, body)
	if resp.Code != CodeOK {
		t.Fatalf("配置端点期望 code=0，实际 %d", resp.Code)
	}
}

// TestStaticDynamicRoutePlaceholder 校验静态导出动态路由（真实 id）命中构建期占位页，而不是回落到首页。
func TestStaticDynamicRoutePlaceholder(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatalf("创建目录失败：%v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatalf("写入文件失败：%v", err)
		}
	}
	write("index.html", "<html>首页</html>")
	write("tasks/sample/index.html", "<html>任务详情占位页</html>")
	write("findings/sample/index.html", "<html>字段明细占位页</html>")
	write("reports/sample/index.html", "<html>报告预览占位页</html>")
	write("datasources/sample/edit/index.html", "<html>数据源编辑占位页</html>")
	env := newStaticEnv(t, dir)

	cases := []struct{ url, want string }{
		{"/tasks/1798003557900534200-054eed7efaf1/", "任务详情占位页"},
		{"/tasks/1798003557900534200-054eed7efaf1", "任务详情占位页"},
		{"/findings/abc123/", "字段明细占位页"},
		{"/reports/1798003876606154600-94aadbf6cd63/", "报告预览占位页"},
		{"/datasources/ds-001/edit/", "数据源编辑占位页"},
	}
	for _, c := range cases {
		res, body := doRequest(t, env.handler, http.MethodGet, c.url, "", nil)
		if res.StatusCode != http.StatusOK || !strings.Contains(string(body), c.want) {
			t.Fatalf("动态路由 %s 期望命中「%s」，实际 %d：%s", c.url, c.want, res.StatusCode, string(body))
		}
	}

	// 静态页与未知路径仍保持原行为
	res, body := doRequest(t, env.handler, http.MethodGet, "/unknown-route", "", nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "首页") {
		t.Fatalf("未知路径期望回落首页，实际 %d：%s", res.StatusCode, string(body))
	}
	res, body = doRequest(t, env.handler, http.MethodGet, "/reports/sample/", "", nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "报告预览占位页") {
		t.Fatalf("占位页本身期望直接命中，实际 %d：%s", res.StatusCode, string(body))
	}
}

// TestStaticDirMissingReturns404 校验静态目录不存在时返回 404 且不报错。
func TestStaticDirMissingReturns404(t *testing.T) {
	env := newStaticEnv(t, filepath.Join(t.TempDir(), "not-exist"))
	res, _ := doRequest(t, env.handler, http.MethodGet, "/", "", nil)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("静态目录缺失期望 HTTP 404，实际 %d", res.StatusCode)
	}
	// API 仍应可用
	token := env.login(t)
	res, body := doRequest(t, env.handler, http.MethodGet, "/api/v1/config", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("静态目录缺失时 API 期望 HTTP 200，实际 %d（%s）", res.StatusCode, string(body))
	}
}

// TestSetStaticDirOverride 校验命令行参数覆盖静态目录：覆盖前 404，覆盖后正常托管。
func TestSetStaticDirOverride(t *testing.T) {
	env := newStaticEnv(t, filepath.Join(t.TempDir(), "not-exist"))

	// 覆盖前：静态目录不存在，404
	res, _ := doRequest(t, env.handler, http.MethodGet, "/", "", nil)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("覆盖前期望 HTTP 404，实际 %d", res.StatusCode)
	}

	// 切换工作目录后以相对路径覆盖：内部须转为绝对路径后生效
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("web", 0o700); err != nil {
		t.Fatalf("创建静态目录失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join("web", "index.html"), []byte("<html>覆盖后首页</html>"), 0o600); err != nil {
		t.Fatalf("写入首页失败：%v", err)
	}
	env.server.SetStaticDir("web")

	// 覆盖后：SPA 回落返回新首页
	res, body := doRequest(t, env.handler, http.MethodGet, "/any-route", "", nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "覆盖后首页") {
		t.Fatalf("覆盖后期望 200 且返回新首页，实际 %d：%s", res.StatusCode, string(body))
	}
	if !filepath.IsAbs(env.server.staticDir) {
		t.Fatalf("SetStaticDir 未将相对路径转为绝对路径：%s", env.server.staticDir)
	}
}

// TestStaticPathTraversalBlocked 校验目录穿越被阻断。
func TestStaticPathTraversalBlocked(t *testing.T) {
	root := t.TempDir()
	staticDir := filepath.Join(root, "web")
	if err := os.MkdirAll(staticDir, 0o700); err != nil {
		t.Fatalf("创建静态目录失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"), []byte("<html>首页</html>"), 0o600); err != nil {
		t.Fatalf("写入首页失败：%v", err)
	}
	secret := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(secret, []byte("机密内容"), 0o600); err != nil {
		t.Fatalf("写入机密文件失败：%v", err)
	}
	env := newStaticEnv(t, staticDir)
	res, body := doRequest(t, env.handler, http.MethodGet, "/../secret.txt", "", nil)
	if strings.Contains(string(body), "机密内容") {
		t.Fatalf("目录穿越被穿透，响应含机密内容：%s", string(body))
	}
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNotFound && res.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("目录穿越期望 404／回落首页／路径规范化重定向，实际 %d", res.StatusCode)
	}
	// 路径解析函数须直接阻断越界路径
	if _, ok := env.server.safeStaticPath("../secret.txt"); ok {
		t.Fatal("safeStaticPath 未阻断越界路径")
	}
	_ = port.NowText
}

// newEmbeddedEnv 构造内嵌静态资源测试环境（磁盘 static_dir 指向不存在目录，模拟单文件部署）。
func newEmbeddedEnv(t *testing.T, embedded fs.FS) *testEnv {
	t.Helper()
	env := newTestEnv(t)
	srv, err := newServer(Deps{
		Store:         env.store,
		Cipher:        env.cipher,
		SessionTTLMin: 60,
		StaticDir:     filepath.Join(t.TempDir(), "not-exist"),
		EmbeddedFS:    embedded,
		ConfigEcho:    ConfigEcho{LogLevel: "INFO"},
	})
	if err != nil {
		t.Fatalf("构造 API 处理器失败：%v", err)
	}
	env.handler = srv.routes()
	env.server = srv
	return env
}

// TestStaticEmbeddedFallback 校验磁盘目录缺失时回退内嵌资源：首页、资源、目录页与 SPA 回落。
func TestStaticEmbeddedFallback(t *testing.T) {
	embedded := fstest.MapFS{
		"index.html":               &fstest.MapFile{Data: []byte("<html>内嵌首页</html>")},
		"asset.txt":                &fstest.MapFile{Data: []byte("内嵌资源")},
		"login/index.html":         &fstest.MapFile{Data: []byte("<html>内嵌登录页</html>")},
		"_next/static/chunk.js":    &fstest.MapFile{Data: []byte("console.log(1)")},
	}
	env := newEmbeddedEnv(t, embedded)

	// 首页
	res, body := doRequest(t, env.handler, http.MethodGet, "/", "", nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "内嵌首页") {
		t.Fatalf("内嵌首页期望 200 且内容匹配，实际 %d：%s", res.StatusCode, string(body))
	}

	// 普通资源文件
	res, body = doRequest(t, env.handler, http.MethodGet, "/asset.txt", "", nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "内嵌资源") {
		t.Fatalf("内嵌资源期望 200 且内容匹配，实际 %d：%s", res.StatusCode, string(body))
	}

	// 下划线开头的 _next 目录（Next.js 产物）须可访问
	res, body = doRequest(t, env.handler, http.MethodGet, "/_next/static/chunk.js", "", nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "console.log(1)") {
		t.Fatalf("内嵌 _next 资源期望 200，实际 %d：%s", res.StatusCode, string(body))
	}

	// 目录页：/login/ 命中 login/index.html
	res, body = doRequest(t, env.handler, http.MethodGet, "/login/", "", nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "内嵌登录页") {
		t.Fatalf("内嵌目录页期望 200，实际 %d：%s", res.StatusCode, string(body))
	}

	// SPA 回落：未知路径返回内嵌首页
	res, body = doRequest(t, env.handler, http.MethodGet, "/datasources/import", "", nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "内嵌首页") {
		t.Fatalf("内嵌 SPA 回落期望 200 且返回首页，实际 %d：%s", res.StatusCode, string(body))
	}

	// 非只读方法拒绝
	res, _ = doRequest(t, env.handler, http.MethodPost, "/asset.txt", "", nil)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("内嵌静态资源 POST 期望 404，实际 %d", res.StatusCode)
	}

	// API 仍可用
	token := env.login(t)
	res, _ = doRequest(t, env.handler, http.MethodGet, "/api/v1/config", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("内嵌模式下 API 期望 HTTP 200，实际 %d", res.StatusCode)
	}
}

// TestStaticDiskPriorityOverEmbedded 校验磁盘目录与内嵌资源并存时磁盘优先。
func TestStaticDiskPriorityOverEmbedded(t *testing.T) {
	embedded := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html>内嵌首页</html>")},
	}
	env := newEmbeddedEnv(t, embedded)
	// 指向真实磁盘目录（含不同内容），SetStaticDir 覆盖后应以磁盘为准
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>磁盘首页</html>"), 0o600); err != nil {
		t.Fatalf("写入首页失败：%v", err)
	}
	env.server.SetStaticDir(dir)
	res, body := doRequest(t, env.handler, http.MethodGet, "/", "", nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "磁盘首页") {
		t.Fatalf("磁盘优先期望返回磁盘首页，实际 %d：%s", res.StatusCode, string(body))
	}
	// 切回不存在的目录后应回落内嵌资源
	env.server.SetStaticDir(filepath.Join(t.TempDir(), "not-exist"))
	res, body = doRequest(t, env.handler, http.MethodGet, "/", "", nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), "内嵌首页") {
		t.Fatalf("磁盘目录缺失时期望回落内嵌首页，实际 %d：%s", res.StatusCode, string(body))
	}
}
