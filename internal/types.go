package internal

import (
	"os"
	"path/filepath"
)

// AppName 是应用与数据目录名称，保持与原 Electron 版本一致以兼容已有数据。
const AppName = "note"

// AppVersion 是当前应用版本号。
const AppVersion = "1.0.0"

// SearchPageSize 是聚合搜索每页返回的条目数量。
const SearchPageSize = 10

// Item 表示书架中的单条作品记录。
type Item struct {
	ID            int64    `json:"id"`
	Category      string   `json:"category"`
	Title         string   `json:"title"`
	OriginalTitle string   `json:"originalTitle"`
	Year          *int     `json:"year"`
	Producer      string   `json:"producer"`
	CoverPath     string   `json:"coverPath"`
	Status        string   `json:"status"`
	Rating        *float64 `json:"rating"`
	Review        string   `json:"review"`
	Tags          []string `json:"tags"`
	Source        string   `json:"source"`
	SourceID      string   `json:"sourceId"`
	CreatedAt     int64    `json:"createdAt"`
	UpdatedAt     int64    `json:"updatedAt"`
}

// ItemInput 表示新增或更新作品时的表单数据。
type ItemInput struct {
	Category      string   `json:"category"`
	Title         string   `json:"title"`
	OriginalTitle string   `json:"originalTitle"`
	Year          *int     `json:"year"`
	Producer      string   `json:"producer"`
	CoverPath     string   `json:"coverPath"`
	Status        string   `json:"status"`
	Rating        *float64 `json:"rating"`
	Review        string   `json:"review"`
	Tags          []string `json:"tags"`
	Source        string   `json:"source"`
	SourceID      string   `json:"sourceId"`
}

// ItemFilter 表示作品列表的查询过滤条件。
type ItemFilter struct {
	Category string `json:"category,omitempty"`
	Status   string `json:"status,omitempty"`
	Keyword  string `json:"keyword,omitempty"`
	Tag      string `json:"tag,omitempty"`
}

// CatalogEntry 表示远程数据源返回的作品条目。
type CatalogEntry struct {
	ID            any    `json:"id"`
	Source        string `json:"source"`
	BangumiID     string `json:"bangumiId,omitempty"`
	Title         string `json:"title"`
	OriginalTitle string `json:"originalTitle"`
	Date          string `json:"date"`
	TypeLabel     string `json:"typeLabel"`
	Image         string `json:"image"`
	Category      string `json:"category"`
}

// CatalogPage 表示单个数据源返回的一页搜索结果。
type CatalogPage struct {
	Results []CatalogEntry `json:"results"`
	Total   int            `json:"total"`
}

// SearchResult 是在远程条目基础上附加“是否已在书架中”标记的结果。
type SearchResult struct {
	CatalogEntry
	Exists bool `json:"exists"`
}

// SearchPage 表示聚合搜索的分页返回结果。
type SearchPage struct {
	Results []SearchResult `json:"results"`
	Total   int            `json:"total"`
	Warning string         `json:"warning,omitempty"`
}

// ImportDraft 表示导入外部作品后生成的表单草稿与可选提示。
type ImportDraft struct {
	Input   ItemInput `json:"input"`
	Warning string    `json:"warning"`
}

// DataDir 返回应用本地数据目录（Windows 下为 %APPDATA%\note）。
func DataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, AppName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}
