//go:build !windows

package internal

import "context"

// ListFonts 在非 Windows 平台返回空列表。
func ListFonts(context.Context) ([]string, error) {
	return []string{}, nil
}
