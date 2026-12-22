package accounts

import (
	"database/sql"
	"time"
)

// Category groups accounts: a site, a client, a team.
type Category struct {
	ID   int64
	Name string
	Sort int
}

// Item is one account: what it is, who it is, and the secret kept encrypted.
type Item struct {
	ID         int64
	CategoryID int64
	Title      string
	User       string
	Secret     string // sealed, as seal wrote it
	URL        string
	Note       string
	Updated    time.Time
}

// Store keeps the accounts in the app's SQLite file.
type Store struct {
	db *sql.DB
}

// NewStore makes the tables if they are not there.
func NewStore(db *sql.DB) (*Store, error) {
	s := &Store{db: db}
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS acc_category (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL DEFAULT '',
			sort INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS acc_item (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			category_id INTEGER NOT NULL DEFAULT 0,
			title TEXT NOT NULL DEFAULT '',
			user TEXT NOT NULL DEFAULT '',
			secret TEXT NOT NULL DEFAULT '',
			url TEXT NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			updated INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS acc_meta (
			k TEXT PRIMARY KEY,
			v TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS acc_item_cat ON acc_item (category_id)`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Meta reads a setting of the tool, as the salt and the hash of the password.
func (s *Store) Meta(k string) string {
	var v string
	if err := s.db.QueryRow(`SELECT v FROM acc_meta WHERE k = ?`, k).Scan(&v); err != nil {
		return ""
	}
	return v
}

// SetMeta writes one.
func (s *Store) SetMeta(k, v string) error {
	_, err := s.db.Exec(`INSERT INTO acc_meta (k, v) VALUES (?, ?)
		ON CONFLICT(k) DO UPDATE SET v = excluded.v`, k, v)
	return err
}

// Categories are the groups, in the order the list shows them.
func (s *Store) Categories() []Category {
	rows, err := s.db.Query(`SELECT id, name, sort FROM acc_category ORDER BY sort, id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Sort); err != nil {
			continue
		}
		out = append(out, c)
	}
	return out
}

// SaveCategory adds a group or renames one.
func (s *Store) SaveCategory(c Category) (int64, error) {
	if c.ID != 0 {
		_, err := s.db.Exec(`UPDATE acc_category SET name = ?, sort = ? WHERE id = ?`,
			c.Name, c.Sort, c.ID)
		return c.ID, err
	}
	res, err := s.db.Exec(`INSERT INTO acc_category (name, sort) VALUES (?, ?)`, c.Name, c.Sort)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteCategory drops a group, and keeps its accounts under no group.
func (s *Store) DeleteCategory(id int64) error {
	if _, err := s.db.Exec(`UPDATE acc_item SET category_id = 0 WHERE category_id = ?`, id); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM acc_category WHERE id = ?`, id)
	return err
}

// Items are the accounts of a group, or all when category is zero.
func (s *Store) Items(category int64) []Item {
	rows, err := s.db.Query(`SELECT id, category_id, title, user, secret, url, note, updated
		FROM acc_item WHERE (? = 0 OR category_id = ?) ORDER BY title, id`, category, category)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var it Item
		var updated int64
		if err := rows.Scan(&it.ID, &it.CategoryID, &it.Title, &it.User, &it.Secret,
			&it.URL, &it.Note, &updated); err != nil {
			continue
		}
		if updated > 0 {
			it.Updated = time.Unix(updated, 0)
		}
		out = append(out, it)
	}
	return out
}

// SaveItem adds an account or changes one.
func (s *Store) SaveItem(it Item) (int64, error) {
	now := time.Now().Unix()
	if it.ID != 0 {
		_, err := s.db.Exec(`UPDATE acc_item SET category_id = ?, title = ?, user = ?, secret = ?,
			url = ?, note = ?, updated = ? WHERE id = ?`,
			it.CategoryID, it.Title, it.User, it.Secret, it.URL, it.Note, now, it.ID)
		return it.ID, err
	}
	res, err := s.db.Exec(`INSERT INTO acc_item (category_id, title, user, secret, url, note, updated)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		it.CategoryID, it.Title, it.User, it.Secret, it.URL, it.Note, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteItem drops an account.
func (s *Store) DeleteItem(id int64) error {
	_, err := s.db.Exec(`DELETE FROM acc_item WHERE id = ?`, id)
	return err
}
