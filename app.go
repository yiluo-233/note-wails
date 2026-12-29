package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	goruntime "runtime"
	"sync"

	"note-wails/internal"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	updateRepoOwner = "yiluo-233"
	updateRepoName  = "note"
)

// App 负责连接 Wails 运行时与内部业务服务，所有导出方法会自动绑定给前端调用。
type App struct {
	ctx     context.Context
	dataDir string
	db      *internal.Database
	covers  *internal.CoverStore
	catalog *internal.CatalogService

	updateMu   sync.Mutex
	updateBusy bool
}

// NewApp 初始化数据目录、SQLite 数据库、封面存储与聚合搜索服务。
func NewApp() (*App, error) {
	dataDir, err := internal.DataDir()
	if err != nil {
		return nil, err
	}
	db, err := internal.OpenDatabase(filepath.Join(dataDir, "library.db"))
	if err != nil {
		return nil, err
	}
	covers, err := internal.NewCoverStore(dataDir)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	bangumi := internal.NewBangumiClient(db, covers)
	neo := internal.NewNeoClient(db, covers)
	catalog := internal.NewCatalogService(db, bangumi, neo)

	return &App{
		dataDir: dataDir,
		db:      db,
		covers:  covers,
		catalog: catalog,
	}, nil
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) beforeClose(ctx context.Context) bool {
	maximized := runtime.WindowIsMaximised(ctx)
	width, height := runtime.WindowGetSize(ctx)
	if maximized {
		// 最大化时保留之前记录的正常窗口尺寸，避免下次还原时铺满全屏。
		prev := internal.LoadWindowState(a.dataDir)
		width, height = prev.Width, prev.Height
	}
	_ = internal.SaveWindowState(a.dataDir, internal.WindowState{
		Width:     width,
		Height:    height,
		Maximized: maximized,
	})
	return false
}

func (a *App) shutdown(context.Context) {
	_ = a.db.Close()
}

// GetPlatform 返回与 Node.js process.platform 兼容的平台标识。
func (a *App) GetPlatform() string {
	switch goruntime.GOOS {
	case "windows":
		return "win32"
	case "darwin":
		return "darwin"
	default:
		return goruntime.GOOS
	}
}

// ListItems 按筛选条件返回书架作品列表。
func (a *App) ListItems(filter internal.ItemFilter) ([]internal.Item, error) {
	return a.db.ListItems(filter)
}

// AddItem 新增作品并返回落库后的完整记录。
func (a *App) AddItem(input internal.ItemInput) (internal.Item, error) {
	return a.db.AddItem(input)
}

// UpdateItem 更新指定作品记录。
func (a *App) UpdateItem(id int64, input internal.ItemInput) (*internal.Item, error) {
	return a.db.UpdateItem(id, input)
}

// DeleteItem 删除单条作品记录。
func (a *App) DeleteItem(id int64) error {
	return a.db.DeleteItem(id)
}

// DeleteItems 批量删除作品记录。
func (a *App) DeleteItems(ids []int64) error {
	return a.db.DeleteItems(ids)
}

// ListTags 返回所有已使用标签。
func (a *App) ListTags() ([]string, error) {
	return a.db.ListTags()
}

// PickCover 打开系统图片选择框并复制所选图片到本地封面目录。
func (a *App) PickCover() (string, error) {
	selected, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择封面图片",
		Filters: []runtime.FileFilter{
			{
				DisplayName: "图片 (*.jpg;*.jpeg;*.png;*.webp;*.gif)",
				Pattern:     "*.jpg;*.jpeg;*.png;*.webp;*.gif",
			},
		},
	})
	if err != nil || selected == "" {
		return "", err
	}
	return a.covers.ImportLocalFile(selected)
}

// SearchCatalog 在 Bangumi 与 NeoDB 中聚合检索作品。
func (a *App) SearchCatalog(keyword, category string, offset int) (internal.SearchPage, error) {
	return a.catalog.Search(a.ctx, keyword, category, offset)
}

// ImportCatalog 导入外部作品详情与封面并返回表单草稿。
func (a *App) ImportCatalog(source, id string) (internal.ImportDraft, error) {
	return a.catalog.Import(a.ctx, source, id)
}

// ListFonts 返回系统已安装字体列表。
func (a *App) ListFonts() ([]string, error) {
	return internal.ListFonts(a.ctx)
}

// SetTheme 同步窗口深浅色主题。
func (a *App) SetTheme(theme string, _ bool) error {
	switch theme {
	case "dark":
		runtime.WindowSetDarkTheme(a.ctx)
		return nil
	case "light":
		runtime.WindowSetLightTheme(a.ctx)
		return nil
	default:
		return errors.New("无效主题")
	}
}

// CheckForUpdates 检查 GitHub Releases 最新版本并弹窗提示。
func (a *App) CheckForUpdates() error {
	a.updateMu.Lock()
	if a.updateBusy {
		a.updateMu.Unlock()
		_, _ = runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
			Type:    runtime.InfoDialog,
			Title:   "note 更新",
			Message: "正在检查更新，请稍候。",
		})
		return nil
	}
	a.updateBusy = true
	a.updateMu.Unlock()

	defer func() {
		a.updateMu.Lock()
		a.updateBusy = false
		a.updateMu.Unlock()
	}()

	release, err := internal.CheckLatestRelease(a.ctx, updateRepoOwner, updateRepoName)
	if err != nil {
		_, _ = runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
			Type:    runtime.ErrorDialog,
			Title:   "note 更新",
			Message: "无法连接更新服务，请检查网络或代理是否能访问 GitHub 后重试。",
		})
		return nil
	}
	if release == nil {
		_, _ = runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
			Type:    runtime.InfoDialog,
			Title:   "note 更新",
			Message: "尚未发布可用的更新。",
		})
		return nil
	}
	if !internal.IsNewerVersion(internal.AppVersion, release.Version) {
		_, _ = runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
			Type:    runtime.InfoDialog,
			Title:   "note 更新",
			Message: fmt.Sprintf("当前已是最新版本（%s）。", internal.AppVersion),
		})
		return nil
	}

	choice, _ := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
		Type:          runtime.QuestionDialog,
		Title:         "note 更新",
		Message:       fmt.Sprintf("发现新版本 note %s（当前版本 %s），是否前往下载页面？", release.Version, internal.AppVersion),
		Buttons:       []string{"前往下载", "稍后"},
		DefaultButton: "前往下载",
		CancelButton:  "稍后",
	})
	if choice == "前往下载" && release.HTMLURL != "" {
		runtime.BrowserOpenURL(a.ctx, release.HTMLURL)
	}
	return nil
}
