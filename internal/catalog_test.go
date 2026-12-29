package internal

import "testing"

func TestNormalizeAndMergeCatalogEntries(t *testing.T) {
	if got := NormalizeSearchText("Ｓｔｅｉｎｓ；Ｇａｔｅ 0!"); got != "steinsgate0" {
		t.Fatalf("unexpected normalized text: %q", got)
	}

	items := []CatalogEntry{
		{ID: 1, Source: "bangumi", BangumiID: "100", Title: "命运石之门 0", OriginalTitle: "Steins;Gate 0"},
		{ID: "tv/abc", Source: "neodb", BangumiID: "100", Title: "重复的 NeoDB 条目"},
		{ID: 2, Source: "bangumi", BangumiID: "200", Title: "命运石之门", OriginalTitle: "Steins;Gate"},
	}

	merged := MergeCatalogEntries(items, "命运石之门")
	if len(merged) != 2 {
		t.Fatalf("expected 2 merged entries, got %d", len(merged))
	}
	// 完全匹配应排在包含匹配之前
	if merged[0].item.Title != "命运石之门" {
		t.Fatalf("expected exact match first, got %q", merged[0].item.Title)
	}
	// 合并后应同时保留两个来源的判重键
	if _, ok := merged[1].sourceKeys["neodb:tv/abc"]; !ok {
		t.Fatalf("expected merged source key neodb:tv/abc")
	}
	if _, ok := merged[1].sourceKeys["bangumi:100"]; !ok {
		t.Fatalf("expected merged source key bangumi:100")
	}
}
