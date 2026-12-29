package internal

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxCoverBytes = 15 * 1024 * 1024

var coverContentExtensions = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// CoverStore 管理本地封面图片的导入、远程缓存与 HTTP 读取。
type CoverStore struct {
	dir    string
	client *http.Client
}

// NewCoverStore 创建封面存储并确保目录存在。
func NewCoverStore(dataDir string) (*CoverStore, error) {
	dir := filepath.Join(dataDir, "covers")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &CoverStore{
		dir: dir,
		client: &http.Client{
			Timeout: 15 * time.Second,
			// 禁止重定向，避免跳转到未校验的外部地址。
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return errors.New("禁止重定向")
			},
		},
	}, nil
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ImportLocalFile 将用户选择的本地图片复制到封面目录并返回新文件名。
func (s *CoverStore) ImportLocalFile(srcPath string) (string, error) {
	if srcPath == "" {
		return "", nil
	}
	ext := strings.ToLower(filepath.Ext(srcPath))
	name := newUUID() + ext
	dstPath := filepath.Join(s.dir, name)

	in, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer in.Close()

	out, err := os.Create(dstPath)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dstPath)
		return "", err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dstPath)
		return "", err
	}
	return name, nil
}

// Download 下载已通过来源校验的远程封面；失败只返回提示，不中断作品导入。
func (s *CoverStore) Download(ctx context.Context, rawURL, failureMessage string) (string, string) {
	if rawURL == "" {
		return "", ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", failureMessage
	}
	req.Header.Set("User-Agent", "note/1.0 (personal desktop library)")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", failureMessage
	}
	defer resp.Body.Close()

	contentType := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	ext, ok := coverContentExtensions[contentType]
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !ok {
		return "", failureMessage
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCoverBytes+1))
	if err != nil || len(data) > maxCoverBytes {
		return "", failureMessage
	}

	name := newUUID() + ext
	if err := os.WriteFile(filepath.Join(s.dir, name), data, 0o644); err != nil {
		return "", failureMessage
	}
	return name, ""
}

// Handler 提供 /covers/<文件名> 的本地封面静态读取服务。
func (s *CoverStore) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/covers/") {
			http.NotFound(w, r)
			return
		}
		rawName := strings.TrimPrefix(r.URL.Path, "/covers/")
		decoded, err := url.PathUnescape(rawName)
		if err != nil || decoded == "" {
			http.NotFound(w, r)
			return
		}
		name := filepath.Base(decoded)
		if name == "." || name == "/" || name == `\` {
			http.NotFound(w, r)
			return
		}
		fullPath := filepath.Join(s.dir, name)
		http.ServeFile(w, r, fullPath)
	})
}
