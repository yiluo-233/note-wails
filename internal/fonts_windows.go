//go:build windows

package internal

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
)

var (
	fontsMu     sync.Mutex
	cachedFonts []string
)

func encodeUTF16LEBase64(script string) string {
	u16 := utf16.Encode([]rune(script))
	buf := make([]byte, len(u16)*2)
	for i, v := range u16 {
		buf[i*2] = byte(v)
		buf[i*2+1] = byte(v >> 8)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

// ListFonts 读取 Windows 已安装字体列表并缓存结果，失败后允许下次重试。
func ListFonts(ctx context.Context) ([]string, error) {
	fontsMu.Lock()
	if cachedFonts != nil {
		out := append([]string(nil), cachedFonts...)
		fontsMu.Unlock()
		return out, nil
	}
	fontsMu.Unlock()

	script := `
[Console]::OutputEncoding = [Text.Encoding]::UTF8
Add-Type -AssemblyName System.Drawing
$collection = New-Object System.Drawing.Text.InstalledFontCollection
try {
  ConvertTo-Json -InputObject @(
    $collection.Families | ForEach-Object { $_.Name } | Sort-Object -Unique
  ) -Compress
} finally {
  $collection.Dispose()
}
`
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		runCtx,
		"powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-EncodedCommand",
		encodeUTF16LEBase64(script),
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	trimmed := strings.TrimSpace(strings.TrimPrefix(string(output), "\uFEFF"))
	var raw []string
	if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
		return nil, errors.New("字体列表格式无效")
	}

	fonts := make([]string, 0, len(raw))
	for _, name := range raw {
		if name != "" && !strings.HasPrefix(name, "@") {
			fonts = append(fonts, name)
		}
	}

	fontsMu.Lock()
	cachedFonts = fonts
	fontsMu.Unlock()

	return append([]string(nil), fonts...), nil
}
