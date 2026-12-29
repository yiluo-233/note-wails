package internal

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Database 封装本地 SQLite 作品库操作。
type Database struct {
	db *sql.DB
}

// OpenDatabase 打开并初始化 SQLite 数据库与表结构。
func OpenDatabase(dbPath string) (*Database, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	// SQLite 单连接写入更稳定，避免并发锁冲突。
	db.SetMaxOpenConns(1)

	schema := `
		PRAGMA journal_mode = WAL;
		CREATE TABLE IF NOT EXISTS items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			category TEXT NOT NULL CHECK (category IN ('novel','anime','movie','galgame')),
			title TEXT NOT NULL,
			original_title TEXT NOT NULL DEFAULT '',
			year INTEGER,
			producer TEXT NOT NULL DEFAULT '',
			cover_path TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL CHECK (status IN ('wish','doing','done')),
			rating REAL CHECK (rating IS NULL OR (rating >= 0 AND rating <= 10 AND rating * 2 = CAST(rating * 2 AS INTEGER))),
			review TEXT NOT NULL DEFAULT '',
			tags TEXT NOT NULL DEFAULT '[]',
			source TEXT NOT NULL DEFAULT 'manual',
			source_id TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_items_category ON items(category);
		CREATE INDEX IF NOT EXISTS idx_items_status ON items(status);
	`
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("初始化数据表失败: %w", err)
	}
	return &Database{db: db}, nil
}

// Close 关闭数据库连接。
func (d *Database) Close() error {
	if d == nil || d.db == nil {
		return nil
	}
	return d.db.Close()
}

func normalizeTags(tags []string) string {
	seen := make(map[string]struct{}, len(tags))
	cleaned := make([]string, 0, len(tags))
	for _, raw := range tags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		cleaned = append(cleaned, tag)
	}
	encoded, err := json.Marshal(cleaned)
	if err != nil {
		return "[]"
	}
	return string(encoded)
}

func scanItem(scanner interface{ Scan(dest ...any) error }) (Item, error) {
	var (
		item     Item
		year     sql.NullInt64
		rating   sql.NullFloat64
		tagsJSON string
	)
	err := scanner.Scan(
		&item.ID,
		&item.Category,
		&item.Title,
		&item.OriginalTitle,
		&year,
		&item.Producer,
		&item.CoverPath,
		&item.Status,
		&rating,
		&item.Review,
		&tagsJSON,
		&item.Source,
		&item.SourceID,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return Item{}, err
	}
	if year.Valid {
		v := int(year.Int64)
		item.Year = &v
	}
	if rating.Valid {
		v := rating.Float64
		item.Rating = &v
	}
	var tags []string
	if err := json.Unmarshal([]byte(tagsJSON), &tags); err != nil || tags == nil {
		tags = []string{}
	}
	item.Tags = tags
	return item, nil
}

const itemColumns = `id, category, title, original_title, year, producer, cover_path, status, rating, review, tags, source, source_id, created_at, updated_at`

// ListItems 按条件查询作品列表，默认按更新时间倒序返回。
func (d *Database) ListItems(filter ItemFilter) ([]Item, error) {
	var where []string
	var args []any

	if filter.Category != "" {
		where = append(where, "category = ?")
		args = append(args, filter.Category)
	}
	if filter.Status != "" {
		where = append(where, "status = ?")
		args = append(args, filter.Status)
	}
	if filter.Keyword != "" {
		where = append(where, "(title LIKE ? OR original_title LIKE ?)")
		kw := "%" + filter.Keyword + "%"
		args = append(args, kw, kw)
	}
	if filter.Tag != "" {
		where = append(where, "EXISTS (SELECT 1 FROM json_each(items.tags) WHERE value = ?)")
		args = append(args, filter.Tag)
	}

	query := "SELECT " + itemColumns + " FROM items"
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY updated_at DESC"

	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]Item, 0)
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// GetItem 按主键查询单条作品，不存在时返回 nil。
func (d *Database) GetItem(id int64) (*Item, error) {
	row := d.db.QueryRow("SELECT "+itemColumns+" FROM items WHERE id = ?", id)
	item, err := scanItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// HasSourceItem 检查指定来源的作品是否已存在于书架中。
func (d *Database) HasSourceItem(source, sourceID string) (bool, error) {
	var exists int
	err := d.db.QueryRow("SELECT 1 FROM items WHERE source = ? AND source_id = ?", source, sourceID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// ListSourceKeys 返回当前书架中所有作品的 "source:sourceId" 集合。
func (d *Database) ListSourceKeys() (map[string]struct{}, error) {
	rows, err := d.db.Query("SELECT source, source_id FROM items")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	keys := make(map[string]struct{})
	for rows.Next() {
		var source, sourceID string
		if err := rows.Scan(&source, &sourceID); err != nil {
			return nil, err
		}
		keys[source+":"+sourceID] = struct{}{}
	}
	return keys, rows.Err()
}

// AddItem 新增作品记录，外部来源会自动判重。
func (d *Database) AddItem(input ItemInput) (Item, error) {
	if (input.Source == "bangumi" || input.Source == "neodb") && input.SourceID != "" {
		exists, err := d.HasSourceItem(input.Source, input.SourceID)
		if err != nil {
			return Item{}, err
		}
		if exists {
			return Item{}, errors.New("该作品已在书架中")
		}
	}

	now := time.Now().UnixMilli()
	source := input.Source
	if source == "" {
		source = "manual"
	}
	res, err := d.db.Exec(
		`INSERT INTO items (category, title, original_title, year, producer, cover_path, status, rating, review, tags, source, source_id, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		input.Category,
		strings.TrimSpace(input.Title),
		input.OriginalTitle,
		input.Year,
		input.Producer,
		input.CoverPath,
		input.Status,
		input.Rating,
		input.Review,
		normalizeTags(input.Tags),
		source,
		input.SourceID,
		now,
		now,
	)
	if err != nil {
		return Item{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Item{}, err
	}
	item, err := d.GetItem(id)
	if err != nil {
		return Item{}, err
	}
	if item == nil {
		return Item{}, errors.New("新增作品后读取失败")
	}
	return *item, nil
}

// UpdateItem 更新指定作品记录，不存在时返回 nil。
func (d *Database) UpdateItem(id int64, input ItemInput) (*Item, error) {
	source := input.Source
	if source == "" {
		source = "manual"
	}
	_, err := d.db.Exec(
		`UPDATE items SET category=?, title=?, original_title=?, year=?, producer=?, cover_path=?, status=?, rating=?, review=?, tags=?, source=?, source_id=?, updated_at=? WHERE id=?`,
		input.Category,
		strings.TrimSpace(input.Title),
		input.OriginalTitle,
		input.Year,
		input.Producer,
		input.CoverPath,
		input.Status,
		input.Rating,
		input.Review,
		normalizeTags(input.Tags),
		source,
		input.SourceID,
		time.Now().UnixMilli(),
		id,
	)
	if err != nil {
		return nil, err
	}
	return d.GetItem(id)
}

// DeleteItem 删除单条作品记录。
func (d *Database) DeleteItem(id int64) error {
	_, err := d.db.Exec("DELETE FROM items WHERE id = ?", id)
	return err
}

// DeleteItems 在事务中批量删除作品记录。
func (d *Database) DeleteItems(ids []int64) error {
	for _, id := range ids {
		if id <= 0 {
			return errors.New("无效作品 ID")
		}
	}
	if len(ids) == 0 {
		return nil
	}

	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare("DELETE FROM items WHERE id = ?")
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()

	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if _, err := stmt.Exec(id); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// ListTags 返回所有已使用的唯一标签，按字母顺序排列。
func (d *Database) ListTags() ([]string, error) {
	rows, err := d.db.Query("SELECT DISTINCT value FROM items, json_each(items.tags) ORDER BY value")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tags := make([]string, 0)
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}
