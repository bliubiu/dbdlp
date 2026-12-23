package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	apprule "dbdlp/internal/application/rule"
)

// TestColumnKeywordsEndpoints 列名关键词映射端点：
// GET 返回内置默认（Seed 后 DB 有值）；PUT 整体替换；YAML 物料携带该段导入生效。
func TestColumnKeywordsEndpoints(t *testing.T) {
	env := newTestEnv(t)
	svc := apprule.NewService(env.store)
	if err := svc.Seed(context.Background()); err != nil {
		t.Fatal(err)
	}
	env.server.ruleSvc = svc
	if _, _, err := svc.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, body := doRequest(t, env.handler, http.MethodPost, "/api/v1/auth/login", "",
		map[string]string{"username": "admin", "password": testAdminPassword})
	loginData, _ := decodeResp(t, body).Data.(map[string]any)
	token, _ := loginData["token"].(string)
	if token == "" {
		t.Fatalf("登录未返回令牌：%s", string(body))
	}

	// 1）GET：Seed 后应含内置默认
	res, body := doRequest(t, env.handler, http.MethodGet, "/api/v1/rules/keywords", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("读取关键词失败：%d %s", res.StatusCode, string(body))
	}
	data := decodeResp(t, body).Data.(map[string]any)
	kw, ok := data["keywords"].(map[string]any)
	if !ok || len(kw) == 0 {
		t.Fatalf("关键词映射应非空：%v", data)
	}

	// 2）PUT：替换为企业习惯关键词
	res, body = doRequest(t, env.handler, http.MethodPut, "/api/v1/rules/keywords", token,
		map[string]any{"keywords": map[string]any{
			"ID_CARD": []string{"证件号码", "证件号"},
		}})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("保存关键词失败：%d %s", res.StatusCode, string(body))
	}
	saved := decodeResp(t, body).Data.(map[string]any)["keywords"].(map[string]any)
	if len(saved) != 1 {
		t.Fatalf("替换语义应为整体覆盖：%v", saved)
	}
	if arr, _ := saved["ID_CARD"].([]any); len(arr) != 2 {
		t.Fatalf("ID_CARD 关键词应为 2 项：%v", arr)
	}

	// 3）DB 持久化：重新 GET 结果一致
	res, body = doRequest(t, env.handler, http.MethodGet, "/api/v1/rules/keywords", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("复读关键词失败：%d %s", res.StatusCode, string(body))
	}
	again := decodeResp(t, body).Data.(map[string]any)["keywords"].(map[string]any)
	if len(again) != 1 {
		t.Fatalf("关键词应持久化：%v", again)
	}

	// 4）YAML 物料导入：声明 column_match_keywords 段即整体替换
	yamlBody := `version: "1.0.0"
rules:
  - rule_id: MOBILE_PHONE
    sensitive_type: MOBILE_PHONE
    enabled: true
    regex: '^1[3-9][0-9]{9}$'
    verifier: mobile_segment
    threshold: 0.8
column_match_keywords:
  MOBILE_PHONE:
    - 客户手机
`
	res, body = doRequest(t, env.handler, http.MethodPost, "/api/v1/rules/import", token,
		map[string]string{"content": yamlBody})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("导入物料失败：%d %s", res.StatusCode, string(body))
	}
	res, body = doRequest(t, env.handler, http.MethodGet, "/api/v1/rules/keywords", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("导入后读取关键词失败：%d %s", res.StatusCode, string(body))
	}
	imported := decodeResp(t, body).Data.(map[string]any)["keywords"].(map[string]any)
	if len(imported) != 1 {
		t.Fatalf("导入应整体替换关键词映射：%v", imported)
	}
	if _, ok := imported["MOBILE_PHONE"]; !ok {
		t.Fatalf("导入后应含 MOBILE_PHONE：%v", imported)
	}

	// 5）导出物料应含 column_match_keywords 段
	res, exportBody := doRequest(t, env.handler, http.MethodGet, "/api/v1/rules/export", token, nil)
	if res.StatusCode != http.StatusOK || !strings.Contains(string(exportBody), "column_match_keywords") {
		t.Fatalf("导出物料应含关键词段：%d %s", res.StatusCode, string(exportBody))
	}
}
