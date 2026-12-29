package internal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	catalogCacheTTL   = 120 * time.Second
	catalogCacheLimit = 20
	bangumiPageSize   = 100
)

type mergedEntry struct {
	item       CatalogEntry
	sourceKeys map[string]struct{}
}

type catalogData struct {
	entries []mergedEntry
	warning string
}

type cachedCatalogEntry struct {
	key  string
	time time.Time
	data catalogData
}

// CatalogService 聚合 Bangumi 与 NeoDB 搜索结果、提供缓存并标记书架状态。
type CatalogService struct {
	db      *Database
	bangumi *BangumiClient
	neo     *NeoClient

	mu    sync.Mutex
	cache []cachedCatalogEntry
}

// NewCatalogService 创建聚合搜索服务。
func NewCatalogService(db *Database, bangumi *BangumiClient, neo *NeoClient) *CatalogService {
	return &CatalogService{
		db:      db,
		bangumi: bangumi,
		neo:     neo,
	}
}

func (c *CatalogService) allBangumi(ctx context.Context, keyword, category string) ([]CatalogEntry, error) {
	first, err := c.bangumi.Search(ctx, keyword, category, 0, bangumiPageSize)
	if err != nil {
		return nil, err
	}
	rows := append([]CatalogEntry(nil), first.Results...)
	for offset := bangumiPageSize; offset < first.Total; offset += bangumiPageSize {
		page, err := c.bangumi.Search(ctx, keyword, category, offset, bangumiPageSize)
		if err != nil {
			return nil, err
		}
		rows = append(rows, page.Results...)
	}
	return rows, nil
}

// MergeCatalogEntries 优先保留 Bangumi 资料，合并重复条目并按标题匹配度稳定排序。
func MergeCatalogEntries(items []CatalogEntry, keyword string) []mergedEntry {
	unique := make(map[string]*mergedEntry, len(items))
	order := make([]string, 0, len(items))

	for _, item := range items {
		sourceKey := fmt.Sprintf("%s:%v", item.Source, item.ID)
		key := sourceKey
		if item.BangumiID != "" {
			key = "bangumi:" + item.BangumiID
		}
		entry, ok := unique[key]
		if !ok {
			entry = &mergedEntry{
				item:       item,
				sourceKeys: make(map[string]struct{}),
			}
			unique[key] = entry
			order = append(order, key)
		}
		entry.sourceKeys[sourceKey] = struct{}{}
		entry.sourceKeys[key] = struct{}{}
	}

	result := make([]mergedEntry, 0, len(order))
	for _, key := range order {
		result = append(result, *unique[key])
	}

	query := NormalizeSearchText(keyword)
	score := func(entry mergedEntry) int {
		a := TitleMatchScore(entry.item.Title, query)
		b := TitleMatchScore(entry.item.OriginalTitle, query)
		if a > b {
			return a
		}
		return b
	}
	sort.SliceStable(result, func(i, j int) bool {
		return score(result[i]) > score(result[j])
	})
	return result
}

func (c *CatalogService) fetchCatalog(ctx context.Context, keyword, category string) (catalogData, error) {
	var (
		wg       sync.WaitGroup
		bgmItems []CatalogEntry
		bgmErr   error
		neoItems []CatalogEntry
		neoErr   error
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		bgmItems, bgmErr = c.allBangumi(ctx, keyword, category)
	}()
	go func() {
		defer wg.Done()
		neoItems, neoErr = c.neo.Search(ctx, keyword, category)
	}()
	wg.Wait()

	if bgmErr != nil && neoErr != nil {
		return catalogData{}, errors.New("搜索失败，请重试")
	}

	items := make([]CatalogEntry, 0, len(bgmItems)+len(neoItems))
	if bgmErr == nil {
		items = append(items, bgmItems...)
	}
	if neoErr == nil {
		items = append(items, neoItems...)
	}

	var warnings []string
	if bgmErr != nil {
		warnings = append(warnings, "Bangumi 暂时不可用")
	}
	if neoErr != nil {
		warnings = append(warnings, "NeoDB 暂时不可用")
	}
	return catalogData{
		entries: MergeCatalogEntries(items, keyword),
		warning: strings.Join(warnings, "；"),
	}, nil
}

func (c *CatalogService) cachedCatalog(ctx context.Context, keyword, category string) (catalogData, error) {
	rawKey, _ := json.Marshal([]string{keyword, category})
	key := string(rawKey)

	c.mu.Lock()
	for i := range c.cache {
		if c.cache[i].key == key && time.Since(c.cache[i].time) <= catalogCacheTTL {
			data := c.cache[i].data
			c.mu.Unlock()
			return data, nil
		}
	}
	c.mu.Unlock()

	data, err := c.fetchCatalog(ctx, keyword, category)
	if err != nil {
		return catalogData{}, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.cache {
		if c.cache[i].key == key {
			c.cache[i] = cachedCatalogEntry{key: key, time: time.Now(), data: data}
			return data, nil
		}
	}
	c.cache = append(c.cache, cachedCatalogEntry{key: key, time: time.Now(), data: data})
	if len(c.cache) > catalogCacheLimit {
		c.cache = c.cache[1:]
	}
	return data, nil
}

// Search 聚合检索远程作品并返回指定分页，同时标记是否已在本地书架中。
func (c *CatalogService) Search(ctx context.Context, keyword, category string, offset int) (SearchPage, error) {
	trimmed := strings.TrimSpace(keyword)
	if trimmed == "" || len([]rune(keyword)) > 200 {
		return SearchPage{}, errors.New("请输入 1~200 字的作品名")
	}
	if category != "" && category != "anime" && category != "novel" && category != "movie" && category != "galgame" {
		return SearchPage{}, errors.New("无效分类")
	}
	if offset < 0 {
		return SearchPage{}, errors.New("无效页码")
	}

	data, err := c.cachedCatalog(ctx, trimmed, category)
	if err != nil {
		return SearchPage{}, err
	}
	existing, err := c.db.ListSourceKeys()
	if err != nil {
		return SearchPage{}, err
	}

	end := offset + SearchPageSize
	if offset > len(data.entries) {
		offset = len(data.entries)
	}
	if end > len(data.entries) {
		end = len(data.entries)
	}

	results := make([]SearchResult, 0, end-offset)
	for _, entry := range data.entries[offset:end] {
		exists := false
		for k := range entry.sourceKeys {
			if _, ok := existing[k]; ok {
				exists = true
				break
			}
		}
		results = append(results, SearchResult{
			CatalogEntry: entry.item,
			Exists:       exists,
		})
	}
	return SearchPage{
		Results: results,
		Total:   len(data.entries),
		Warning: data.warning,
	}, nil
}

// Import 根据来源导入单部作品草稿。
func (c *CatalogService) Import(ctx context.Context, source, id string) (ImportDraft, error) {
	switch source {
	case "bangumi":
		numID, err := strconv.Atoi(id)
		if err != nil {
			return ImportDraft{}, errors.New("无效作品 ID")
		}
		return c.bangumi.Import(ctx, numID)
	case "neodb":
		return c.neo.Import(ctx, id)
	default:
		return ImportDraft{}, errors.New("无效来源")
	}
}
