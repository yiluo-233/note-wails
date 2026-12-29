package internal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	bangumiTypes = map[string]int{
		"novel":   1,
		"anime":   2,
		"movie":   6,
		"galgame": 4,
	}
	bangumiCategories = map[int]string{
		1: "novel",
		2: "anime",
		6: "movie",
		4: "galgame",
	}
	bangumiLabels = map[int]string{
		1: "书籍",
		2: "动画",
		6: "三次元",
		4: "视觉小说",
	}
	bangumiYearRe = regexp.MustCompile(`^([1-9]\d{3})`)
)

type bangumiSubject struct {
	ID       int               `json:"id"`
	Type     int               `json:"type"`
	Name     string            `json:"name"`
	NameCN   string            `json:"name_cn"`
	Date     string            `json:"date"`
	Platform string            `json:"platform"`
	Images   *bangumiImages    `json:"images"`
	Infobox  []bangumiInfoItem `json:"infobox"`
}

type bangumiImages struct {
	Common string `json:"common"`
	Large  string `json:"large"`
}

type bangumiInfoItem struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

type bangumiSearchResponse struct {
	Data  []bangumiSubject `json:"data"`
	Total *int             `json:"total"`
}

// BangumiClient 封装 Bangumi API 搜索与详情导入。
type BangumiClient struct {
	client *http.Client
	db     *Database
	covers *CoverStore
}

// NewBangumiClient 创建 Bangumi 客户端。
func NewBangumiClient(db *Database, covers *CoverStore) *BangumiClient {
	return &BangumiClient{
		client: &http.Client{Timeout: 15 * time.Second},
		db:     db,
		covers: covers,
	}
}

func (b *BangumiClient) request(ctx context.Context, path string, body any, target any) error {
	var bodyReader *bytes.Reader
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	} else {
		bodyReader = bytes.NewReader(nil)
	}

	req, err := http.NewRequestWithContext(ctx, method, "https://api.bgm.tv/v0/"+path, bodyReader)
	if err != nil {
		return errors.New("无法连接 Bangumi，请稍后重试")
	}
	req.Header.Set("User-Agent", "note/1.0 (personal desktop library)")
	req.Header.Set("Content-Type", "application/json")

	resp, err := b.client.Do(req)
	if err != nil {
		return errors.New("无法连接 Bangumi，请稍后重试")
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusTooManyRequests {
			return errors.New("Bangumi 请求过于频繁，请稍后再试")
		}
		return fmt.Errorf("Bangumi 请求失败（%d）", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return errors.New("无法连接 Bangumi，请稍后重试")
	}
	return nil
}

func bangumiImageURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.Scheme == "https" && u.Hostname() == "lain.bgm.tv" {
		return u.String()
	}
	return ""
}

// Search 按关键词与可选分类检索 Bangumi 条目。
func (b *BangumiClient) Search(ctx context.Context, keyword, category string, offset, limit int) (CatalogPage, error) {
	trimmed := strings.TrimSpace(keyword)
	if trimmed == "" || len([]rune(keyword)) > 200 {
		return CatalogPage{}, errors.New("请输入 1~200 字的作品名")
	}
	filterTypes := []int{1, 2, 4, 6}
	if category != "" {
		t, ok := bangumiTypes[category]
		if !ok {
			return CatalogPage{}, errors.New("无效分类")
		}
		filterTypes = []int{t}
	}
	if offset < 0 {
		return CatalogPage{}, errors.New("无效页码")
	}

	payload := map[string]any{
		"keyword": trimmed,
		"sort":    "match",
		"filter":  map[string]any{"type": filterTypes},
	}
	var page bangumiSearchResponse
	if err := b.request(ctx, fmt.Sprintf("search/subjects?limit=%d&offset=%d", limit, offset), payload, &page); err != nil {
		return CatalogPage{}, err
	}

	results := make([]CatalogEntry, 0, len(page.Data))
	for _, s := range page.Data {
		cat, ok := bangumiCategories[s.Type]
		if !ok {
			continue
		}
		title := s.NameCN
		if title == "" {
			title = s.Name
		}
		typeLabel := bangumiLabels[s.Type]
		if s.Platform != "" {
			typeLabel = typeLabel + " · " + s.Platform
		}
		img := ""
		if s.Images != nil {
			img = bangumiImageURL(s.Images.Common)
		}
		results = append(results, CatalogEntry{
			ID:            s.ID,
			Source:        "bangumi",
			BangumiID:     strconv.Itoa(s.ID),
			Title:         title,
			OriginalTitle: s.Name,
			Date:          s.Date,
			TypeLabel:     typeLabel,
			Image:         img,
			Category:      cat,
		})
	}

	total := len(results)
	if page.Total != nil {
		total = *page.Total
	}
	return CatalogPage{Results: results, Total: total}, nil
}

func extractBangumiProducer(category string, infobox []bangumiInfoItem) string {
	allowedKeys := map[string]map[string]bool{
		"anime":   {"动画制作": true},
		"novel":   {"作者": true},
		"movie":   {"导演": true},
		"galgame": {"开发": true, "开发商": true, "游戏开发": true},
	}[category]

	var parts []string
	for _, item := range infobox {
		if !allowedKeys[item.Key] {
			continue
		}
		var strVal string
		if err := json.Unmarshal(item.Value, &strVal); err == nil {
			if strVal != "" {
				parts = append(parts, strVal)
			}
			continue
		}
		var listVal []struct {
			V string `json:"v"`
		}
		if err := json.Unmarshal(item.Value, &listVal); err == nil {
			var sub []string
			for _, v := range listVal {
				if v.V != "" {
					sub = append(sub, v.V)
				}
			}
			if len(sub) > 0 {
				parts = append(parts, strings.Join(sub, "、"))
			}
		}
	}
	return strings.Join(parts, "、")
}

// Import 读取 Bangumi 作品详情、下载封面并返回导入草稿。
func (b *BangumiClient) Import(ctx context.Context, id int) (ImportDraft, error) {
	if id <= 0 {
		return ImportDraft{}, errors.New("无效作品 ID")
	}
	idStr := strconv.Itoa(id)
	exists, err := b.db.HasSourceItem("bangumi", idStr)
	if err != nil {
		return ImportDraft{}, err
	}
	if exists {
		return ImportDraft{}, errors.New("该作品已在书架中")
	}

	var s bangumiSubject
	if err := b.request(ctx, fmt.Sprintf("subjects/%d", id), nil, &s); err != nil {
		return ImportDraft{}, err
	}
	category, ok := bangumiCategories[s.Type]
	if !ok {
		return ImportDraft{}, errors.New("暂不支持此作品类型")
	}

	coverSrc := ""
	if s.Images != nil {
		if s.Images.Large != "" {
			coverSrc = bangumiImageURL(s.Images.Large)
		} else {
			coverSrc = bangumiImageURL(s.Images.Common)
		}
	}
	coverPath, warning := b.covers.Download(ctx, coverSrc, "封面下载失败，其余资料已填写，可手动选择封面。")

	var year *int
	if m := bangumiYearRe.FindStringSubmatch(s.Date); len(m) == 2 {
		if y, err := strconv.Atoi(m[1]); err == nil {
			year = &y
		}
	}
	title := s.NameCN
	if title == "" {
		title = s.Name
	}

	return ImportDraft{
		Input: ItemInput{
			Category:      category,
			Title:         title,
			OriginalTitle: s.Name,
			Year:          year,
			Producer:      extractBangumiProducer(category, s.Infobox),
			CoverPath:     coverPath,
			Status:        "wish",
			Rating:        nil,
			Review:        "",
			Tags:          []string{},
			Source:        "bangumi",
			SourceID:      idStr,
		},
		Warning: warning,
	}, nil
}
