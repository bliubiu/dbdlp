// Package application 应用层：编排领域服务与基础设施端口，实现用例。
package application

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// GenID 生成进程内唯一标识（时间纳秒 + 随机十六进制）。
func GenID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%d-%s", time.Now().UnixNano(), hex.EncodeToString(b))
}

// SplitList 拆分范围配置（纳入模式/排除表/排除字段）。
// 兼容：JSON 字符串数组、中英文逗号、中英文分号、换行与制表符。
// 含分号/换行时按分号/换行切分，避免破坏正则中的 {m,n}；否则按逗号切分。
func SplitList(s string) []string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
		var arr []string
		if err := json.Unmarshal([]byte(trimmed), &arr); err == nil {
			return cleanTokens(arr)
		}
	}
	var parts []string
	if containsAny(trimmed, ";；\n\r\t") {
		parts = strings.FieldsFunc(trimmed, func(r rune) bool {
			return r == ';' || r == '；' || r == '\n' || r == '\r' || r == '\t'
		})
	} else {
		parts = strings.FieldsFunc(trimmed, func(r rune) bool {
			return r == ',' || r == '，'
		})
	}
	return cleanTokens(parts)
}

func containsAny(s string, subs string) bool {
	for _, sub := range subs {
		if strings.ContainsRune(s, sub) {
			return true
		}
	}
	return false
}

func cleanTokens(items []string) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		if p := strings.TrimSpace(it); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var patternCache sync.Map

// MatchToken 判断 tok 是否匹配范围列表中的任一项。
// 列表支持中英文逗号/分号/换行分隔或 JSON 数组；普通项为忽略大小写的精确匹配，
// 含正则元字符（如 ^TMP_.*）的项按正则匹配（忽略大小写）。
func MatchToken(list, tok string) bool {
	target := strings.TrimSpace(tok)
	for _, p := range SplitList(list) {
		if strings.EqualFold(p, target) {
			return true
		}
		if hasRegexMeta(p) {
			if re, err := cachedPattern(p); err == nil && re.MatchString(target) {
				return true
			}
		}
	}
	return false
}

func hasRegexMeta(p string) bool {
	return strings.ContainsAny(p, "^$*+?()[]{}|\\")
}

func cachedPattern(p string) (*regexp.Regexp, error) {
	if v, ok := patternCache.Load(p); ok {
		return v.(*regexp.Regexp), nil
	}
	re, err := regexp.Compile("(?i)" + p)
	if err != nil {
		return nil, err
	}
	patternCache.Store(p, re)
	return re, nil
}

// ContainsToken 判断范围串是否匹配 tok（兼容中英文逗号/分号/换行与正则）。
func ContainsToken(csv, tok string) bool {
	return MatchToken(csv, tok)
}

// SplitCSV 拆分逗号分隔串为去空白切片（兼容中英文逗号/分号/换行）。
func SplitCSV(s string) []string {
	return SplitList(s)
}