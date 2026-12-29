package internal

import (
	"path/filepath"
	"testing"
)

func TestDatabaseCRUDAndFiltering(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "library.db")
	db, err := OpenDatabase(dbPath)
	if err != nil {
		t.Fatalf("OpenDatabase failed: %v", err)
	}
	defer db.Close()

	year := 2024
	rating := 8.5
	added, err := db.AddItem(ItemInput{
		Category:      "anime",
		Title:         "  葬送的芙莉莲  ",
		OriginalTitle: "葬送のフリーレン",
		Year:          &year,
		Producer:      "MADHOUSE",
		Status:        "done",
		Rating:        &rating,
		Tags:          []string{"奇幻", " 治愈 ", "奇幻", ""},
		Source:        "bangumi",
		SourceID:      "400602",
	})
	if err != nil {
		t.Fatalf("AddItem failed: %v", err)
	}
	if added.Title != "葬送的芙莉莲" {
		t.Fatalf("expected trimmed title, got %q", added.Title)
	}
	if len(added.Tags) != 2 || added.Tags[0] != "奇幻" || added.Tags[1] != "治愈" {
		t.Fatalf("unexpected tags: %#v", added.Tags)
	}

	// 同来源判重
	if _, err := db.AddItem(ItemInput{
		Category: "anime",
		Title:    "重复条目",
		Status:   "wish",
		Source:   "bangumi",
		SourceID: "400602",
	}); err == nil {
		t.Fatalf("expected duplicate source error")
	}

	// 关键词与标签筛选
	items, err := db.ListItems(ItemFilter{Category: "anime", Keyword: "フリーレン", Tag: "治愈"})
	if err != nil {
		t.Fatalf("ListItems failed: %v", err)
	}
	if len(items) != 1 || items[0].ID != added.ID {
		t.Fatalf("expected 1 filtered item, got %d", len(items))
	}

	// 标签列表
	tags, err := db.ListTags()
	if err != nil {
		t.Fatalf("ListTags failed: %v", err)
	}
	if len(tags) != 2 {
		t.Fatalf("expected 2 unique tags, got %#v", tags)
	}

	// 更新与删除
	updated, err := db.UpdateItem(added.ID, ItemInput{
		Category: "anime",
		Title:    "芙莉莲",
		Status:   "doing",
		Tags:     []string{"冒险"},
		Source:   "bangumi",
		SourceID: "400602",
	})
	if err != nil || updated == nil || updated.Title != "芙莉莲" {
		t.Fatalf("UpdateItem failed: %v %#v", err, updated)
	}

	if err := db.DeleteItems([]int64{added.ID, added.ID}); err != nil {
		t.Fatalf("DeleteItems failed: %v", err)
	}
	remaining, err := db.ListItems(ItemFilter{})
	if err != nil || len(remaining) != 0 {
		t.Fatalf("expected empty library after delete, got %d (%v)", len(remaining), err)
	}
}
