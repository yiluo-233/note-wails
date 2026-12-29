package internal

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// NormalizeSearchText 统一全半角、大小写并去除空白、标点与符号。
func NormalizeSearchText(value string) string {
	nfkc := strings.ToLower(norm.NFKC.String(value))
	var b strings.Builder
	b.Grow(len(nfkc))
	for _, r := range nfkc {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// TitleMatchScore 计算标题与已标准化查询词的匹配度：完全匹配为 2，包含匹配为 1，其余为 0。
func TitleMatchScore(title, normalizedQuery string) int {
	normalized := NormalizeSearchText(title)
	if normalized == normalizedQuery {
		return 2
	}
	if strings.Contains(normalized, normalizedQuery) {
		return 1
	}
	return 0
}
