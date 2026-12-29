package internal

import (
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
	neoAnimGenreRe = regexp.MustCompile(`(?i)animation|动画|動畫|アニメ`)
	neoBgmPathRe   = regexp.MustCompile(`^/subject/(\d+)/?$`)
	neoIDRe        = regexp.MustCompile(`^(book|movie|tv|game)/[a-zA-Z0-9]+$`)
)

type neoItem struct {
	UUID              string `json:"uuid"`
	Category          string `json:"category"`
	Title             string `json:"title"`
	OrigTitle         string `json:"orig_title"`
	DisplayTitle      string `json:"display_title"`
	LocalizedTitle    []struct {
		Lang string `json:"lang"`
		Text string `json:"text"`
	} `json:"localized_title"`
	Genre             []string `json:"genre"`
	CoverImageURL     string   `json:"cover_image_url"`
	Author            []string `json:"author"`
	Director          []string `json:"director"`
	Developer         []string `json:"developer"`
	PubYear           int      `json:"pub_year"`
	Year              int      `json:"year"`
	ReleaseDate       string   `json:"release_date"`
	ReleaseYear       int      `json:"release_year"`
	Credits           []struct {
		Role string `json:"role"`
		Name string `json:"name"`
	} `json:"credits"`
	ExternalResources []struct {
		URL string `json:"url"`
	} `json:"external_resources"`
}

type neoSearchResponse struct {
	Data  []neoItem `json:"data"`
	Pages int       `json:"pages"`
}

// NeoClient 封装 NeoDB API 检索与详情导入。
type NeoClient struct {
	client *http.Client
	db     *Database
	covers *CoverStore
}

// NewNeoClient 创建 NeoDB 客户端。
func NewNeoClient(db *Database, covers *CoverStore) *NeoClient {
	return &NeoClient{
		client: &http.Client{Timeout: 15 * time.Second},
		db:     db,
		covers: covers,
	}
}

func (n *NeoClient) request(ctx context.Context, path string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://neodb.social/api/"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept-Language", "zh-CN")
	req.Header.Set("User-Agent", "note/1.0")

	resp, err := n.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("NeoDB 请求失败（%d）", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(target)
}

func neoCategoryOf(item neoItem) string {
	switch item.Category {
	case "book":
		return "novel"
	case "game":
		return "galgame"
	case "movie", "tv", "tvshow":
		for _, g := range item.Genre {
			if neoAnimGenreRe.MatchString(g) {
				return "anime"
			}
		}
		return "movie"
	default:
		return ""
	}
}

func neoTitleOf(item neoItem) string {
	for _, t := range item.LocalizedTitle {
		lang := strings.ToLower(t.Lang)
		if lang == "zh-cn" || lang == "zh-hans" {
			return t.Text
		}
	}
	for _, t := range item.LocalizedTitle {
		if strings.HasPrefix(t.Lang, "zh") {
			return t.Text
		}
	}
	if item.Title != "" {
		return item.Title
	}
	return item.DisplayTitle
}

func neoBgmID(item neoItem) string {
	for _, r := range item.ExternalResources {
		u, err := url.Parse(r.URL)
		if err != nil {
			continue
		}
		host := u.Hostname()
		if host != "bgm.tv" && host != "bangumi.tv" && host != "chii.in" {
			continue
		}
		if m := neoBgmPathRe.FindStringSubmatch(u.Path); len(m) == 2 {
			return m[1]
		}
	}
	return ""
}

func neoCoverURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.Scheme == "https" && u.Hostname() == "neodb.social" && strings.HasPrefix(u.Path, "/m/") {
		return u.String()
	}
	return ""
}

func (n *NeoClient) fetchKind(ctx context.Context, keyword, kind string) ([]neoItem, error) {
	var items []neoItem
	pages := 1
	for page := 1; page <= pages; page++ {
		q := url.Values{}
		q.Set("query", keyword)
		q.Set("category", kind)
		q.Set("page", strconv.Itoa(page))

		var data neoSearchResponse
		if err := n.request(ctx, "catalog/search?"+q.Encode(), &data); err != nil {
			return nil, err
		}
		if data.Pages > 0 {
			pages = data.Pages
		}
		items = append(items, data.Data...)
	}
	return items, nil
}

// Search 按关键词与可选分类在 NeoDB 中检索作品。
func (n *NeoClient) Search(ctx context.Context, keyword, category string) ([]CatalogEntry, error) {
	kindsByCategory := map[string][]string{
		"novel":   {"book"},
		"galgame": {"game"},
		"anime":   {"movie", "tv"},
		"movie":   {"movie", "tv"},
	}
	kinds := []string{"book", "movie", "tv", "game"}
	if category != "" {
		if k, ok := kindsByCategory[category]; ok {
			kinds = k
		}
	}

	var rawItems []neoItem
	for _, kind := range kinds {
		fetched, err := n.fetchKind(ctx, keyword, kind)
		if err != nil {
			return nil, err
		}
		rawItems = append(rawItems, fetched...)
	}

	typeLabels := map[string]string{
		"anime":   "动画",
		"novel":   "书籍",
		"movie":   "电影",
		"galgame": "视觉小说",
	}

	results := make([]CatalogEntry, 0, len(rawItems))
	for _, item := range rawItems {
		mapped := neoCategoryOf(item)
		if mapped == "" || (category != "" && mapped != category) {
			continue
		}
		prefix := item.Category
		if prefix == "tvshow" {
			prefix = "tv"
		}
		id := prefix + "/" + item.UUID
		date := ""
		switch {
		case item.PubYear > 0:
			date = strconv.Itoa(item.PubYear)
		case item.Year > 0:
			date = strconv.Itoa(item.Year)
		case item.ReleaseYear > 0:
			date = strconv.Itoa(item.ReleaseYear)
		case item.ReleaseDate != "":
			date = item.ReleaseDate
		}
		results = append(results, CatalogEntry{
			ID:            id,
			Source:        "neodb",
			BangumiID:     neoBgmID(item),
			Title:         neoTitleOf(item),
			OriginalTitle: item.OrigTitle,
			Date:          date,
			TypeLabel:     typeLabels[mapped],
			Image:         neoCoverURL(item.CoverImageURL),
			Category:      mapped,
		})
	}
	return results, nil
}

// Import 读取 NeoDB 作品详情、下载封面并返回导入草稿。
func (n *NeoClient) Import(ctx context.Context, id string) (ImportDraft, error) {
	if !neoIDRe.MatchString(id) {
		return ImportDraft{}, errors.New("无效作品 ID")
	}
	var item neoItem
	if err := n.request(ctx, id, &item); err != nil {
		return ImportDraft{}, err
	}
	category := neoCategoryOf(item)
	if category == "" {
		return ImportDraft{}, errors.New("暂不支持此作品类型")
	}
	bgmID := neoBgmID(item)
	existsNeo, err := n.db.HasSourceItem("neodb", id)
	if err != nil {
		return ImportDraft{}, err
	}
	existsBgm := false
	if bgmID != "" {
		existsBgm, err = n.db.HasSourceItem("bangumi", bgmID)
		if err != nil {
			return ImportDraft{}, err
		}
	}
	if existsNeo || existsBgm {
		return ImportDraft{}, errors.New("该作品已在书架中")
	}

	var people []string
	switch category {
	case "novel":
		people = item.Author
	case "galgame":
		people = item.Developer
	case "movie":
		people = item.Director
	}
	if len(people) == 0 {
		role := map[string]string{
			"novel":   "author",
			"galgame": "developer",
			"anime":   "production_company",
			"movie":   "director",
		}[category]
		for _, c := range item.Credits {
			if c.Role == role && c.Name != "" {
				people = append(people, c.Name)
			}
		}
	}

	coverPath, warning := n.covers.Download(ctx, neoCoverURL(item.CoverImageURL), "封面下载失败")

	var year *int
	yearNum := item.PubYear
	if yearNum == 0 {
		yearNum = item.Year
	}
	if yearNum == 0 {
		yearNum = item.ReleaseYear
	}
	if yearNum == 0 && len(item.ReleaseDate) >= 4 {
		if parsed, err := strconv.Atoi(item.ReleaseDate[:4]); err == nil {
			yearNum = parsed
		}
	}
	if yearNum > 0 {
		year = &yearNum
	}

	return ImportDraft{
		Input: ItemInput{
			Category:      category,
			Title:         neoTitleOf(item),
			OriginalTitle: item.OrigTitle,
			Year:          year,
			Producer:      strings.Join(people, "、"),
			CoverPath:     coverPath,
			Status:        "wish",
			Rating:        nil,
			Review:        "",
			Tags:          []string{},
			Source:        "neodb",
			SourceID:      id,
		},
		Warning: warning,
	}, nil
}
