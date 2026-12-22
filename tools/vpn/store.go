package vpn

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Store keeps the tool's configurations in the app's SQLite database.
type Store struct {
	db *sql.DB
}

// NewStore prepares the tables in db.
func NewStore(db *sql.DB) (*Store, error) {
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS vpn_sub (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL DEFAULT '',
			url TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL DEFAULT 0,
			used INTEGER NOT NULL DEFAULT 0,
			total INTEGER NOT NULL DEFAULT 0,
			expire INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS vpn_node (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			sub_id INTEGER NOT NULL DEFAULT 0,
			name TEXT NOT NULL DEFAULT '',
			proto TEXT NOT NULL DEFAULT '',
			host TEXT NOT NULL DEFAULT '',
			port INTEGER NOT NULL DEFAULT 0,
			method TEXT NOT NULL DEFAULT '',
			password TEXT NOT NULL DEFAULT '',
			username TEXT NOT NULL DEFAULT '',
			uuid TEXT NOT NULL DEFAULT '',
			alter_id INTEGER NOT NULL DEFAULT 0,
			security TEXT NOT NULL DEFAULT '',
			flow TEXT NOT NULL DEFAULT '',
			network TEXT NOT NULL DEFAULT 'tcp',
			path TEXT NOT NULL DEFAULT '',
			host_header TEXT NOT NULL DEFAULT '',
			sni TEXT NOT NULL DEFAULT '',
			tls INTEGER NOT NULL DEFAULT 0,
			reality INTEGER NOT NULL DEFAULT 0,
			public_key TEXT NOT NULL DEFAULT '',
			short_id TEXT NOT NULL DEFAULT '',
			fingerprint TEXT NOT NULL DEFAULT '',
			alpn TEXT NOT NULL DEFAULT '',
			edited INTEGER NOT NULL DEFAULT 0,
			origin TEXT NOT NULL DEFAULT '', 
			latency INTEGER NOT NULL DEFAULT -1,
			sort INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS vpn_setting (
			k TEXT PRIMARY KEY,
			v TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS vpn_node_sub ON vpn_node (sub_id)`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}
	// A file written before a column existed gains it, with its default.
	for _, col := range []string{
		`reality INTEGER NOT NULL DEFAULT 0`,
		`public_key TEXT NOT NULL DEFAULT ''`,
		`short_id TEXT NOT NULL DEFAULT ''`,
		`fingerprint TEXT NOT NULL DEFAULT ''`,
		`alpn TEXT NOT NULL DEFAULT ''`,
		`edited INTEGER NOT NULL DEFAULT 0`,
		`origin TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := s.db.Exec(`ALTER TABLE vpn_node ADD COLUMN ` + col); err != nil &&
			!strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}
	// Subscriptions hand out entries that only report traffic and expiry;
	// earlier versions kept them as nodes. The tables exist by now.
	for _, marker := range []string{
		"剩余流量", "距离下次", "下次重置", "套餐到期", "到期时间", "过期时间",
		"流量重置", "订阅地址", "流量：", "剩余：",
	} {
		if _, err := s.db.Exec(`DELETE FROM vpn_node WHERE name LIKE ?`, "%"+marker+"%"); err != nil {
			return err
		}
	}
	return nil
}

// ---- Subscriptions

func (s *Store) Subs() []Subscription {
	rows, err := s.db.Query(`SELECT id, name, url, updated_at, used, total, expire
		FROM vpn_sub ORDER BY id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Subscription
	for rows.Next() {
		var sub Subscription
		var updated, expire int64
		if err := rows.Scan(&sub.ID, &sub.Name, &sub.URL, &updated, &sub.Used, &sub.Total, &expire); err != nil {
			continue
		}
		if updated > 0 {
			sub.Updated = time.Unix(updated, 0)
		}
		if expire > 0 {
			sub.Expire = time.Unix(expire, 0)
		}
		out = append(out, sub)
	}
	return out
}

func (s *Store) SaveSub(sub Subscription) (int64, error) {
	if sub.ID != 0 {
		_, err := s.db.Exec(`UPDATE vpn_sub SET name = ?, url = ?, updated_at = ?, used = ?,
			total = ?, expire = ? WHERE id = ?`,
			sub.Name, sub.URL, unix(sub.Updated), sub.Used, sub.Total, unix(sub.Expire), sub.ID)
		return sub.ID, err
	}
	res, err := s.db.Exec(`INSERT INTO vpn_sub (name, url, updated_at, used, total, expire, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sub.Name, sub.URL, unix(sub.Updated), sub.Used, sub.Total, unix(sub.Expire), time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteSub removes a subscription and the nodes it brought.
func (s *Store) DeleteSub(id int64) error {
	if _, err := s.db.Exec(`DELETE FROM vpn_node WHERE sub_id = ?`, id); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM vpn_sub WHERE id = ?`, id)
	return err
}

// ---- Nodes

func (s *Store) Nodes() []Node {
	rows, err := s.db.Query(`SELECT id, sub_id, name, proto, host, port, method, password,
		username, uuid, alter_id, security, flow, network, path, host_header, sni, tls,
		reality, public_key, short_id, fingerprint, alpn, edited, origin,
		latency, sort FROM vpn_node ORDER BY sort, id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Node
	for rows.Next() {
		var n Node
		var tls, reality, edited int
		if err := rows.Scan(&n.ID, &n.SubID, &n.Name, &n.Proto, &n.Host, &n.Port, &n.Method,
			&n.Password, &n.Username, &n.UUID, &n.AlterID, &n.Security, &n.Flow, &n.Network,
			&n.Path, &n.HostHeader, &n.SNI, &tls, &reality,
			&n.PublicKey, &n.ShortID, &n.Fingerprint, &n.ALPN, &edited, &n.Origin,
			&n.Latency, &n.Sort); err != nil {
			continue
		}
		n.TLS, n.Reality, n.Edited = tls != 0, reality != 0, edited != 0
		out = append(out, n)
	}
	return out
}

func (s *Store) SaveNode(n Node) (int64, error) {
	tls, reality := 0, 0
	if n.TLS {
		tls = 1
	}
	if n.Reality {
		reality = 1
	}
	edited := 0
	if n.Edited {
		edited = 1
	}
	if n.Network == "" {
		n.Network = "tcp"
	}
	if n.ID != 0 {
		_, err := s.db.Exec(`UPDATE vpn_node SET sub_id = ?, name = ?, proto = ?, host = ?, port = ?,
			method = ?, password = ?, username = ?, uuid = ?, alter_id = ?, security = ?, flow = ?,
			network = ?, path = ?, host_header = ?, sni = ?, tls = ?, reality = ?, public_key = ?,
			short_id = ?, fingerprint = ?, alpn = ?, edited = ?, origin = ?, latency = ?, sort = ?
			WHERE id = ?`,
			n.SubID, n.Name, n.Proto, n.Host, n.Port, n.Method, n.Password, n.Username, n.UUID,
			n.AlterID, n.Security, n.Flow, n.Network, n.Path, n.HostHeader, n.SNI, tls, reality,
			n.PublicKey, n.ShortID, n.Fingerprint, n.ALPN, edited, n.Origin, n.Latency, n.Sort, n.ID)
		return n.ID, err
	}
	res, err := s.db.Exec(`INSERT INTO vpn_node (sub_id, name, proto, host, port, method, password,
		username, uuid, alter_id, security, flow, network, path, host_header, sni, tls,
		reality, public_key, short_id, fingerprint, alpn, edited, origin, latency, sort)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.SubID, n.Name, n.Proto, n.Host, n.Port, n.Method, n.Password, n.Username, n.UUID,
		n.AlterID, n.Security, n.Flow, n.Network, n.Path, n.HostHeader, n.SNI, tls, reality,
		n.PublicKey, n.ShortID, n.Fingerprint, n.ALPN, edited, n.Origin, n.Latency, n.Sort)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// NodeKey is what a subscription node is recognised by across refreshes: its
// protocol, address and the name the subscription gave it.
func NodeKey(n Node) string {
	return n.Proto + "|" + n.Host + ":" + fmt.Sprint(n.Port) + "|" + n.Name
}

// NodeByID reads one node back.
func (s *Store) NodeByID(id int64) (Node, bool) {
	for _, n := range s.Nodes() {
		if n.ID == id {
			return n, true
		}
	}
	return Node{}, false
}

func (s *Store) DeleteNode(id int64) error {
	_, err := s.db.Exec(`DELETE FROM vpn_node WHERE id = ?`, id)
	return err
}

// ReplaceSubNodes swaps the nodes of a subscription for a fresh list, in one
// transaction so a half-parsed list never lands.
func (s *Store) ReplaceSubNodes(subID int64, nodes []Node) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// The nodes the user edited are kept by the key they had before the
	// edit, and laid over the fresh copy a refresh brings.
	edits := map[string]Node{}
	rows, err := tx.Query(`SELECT id, name, proto, host, port, method, password, username, uuid,
		alter_id, security, flow, network, path, host_header, sni, tls, reality, public_key,
		short_id, fingerprint, alpn, origin, latency, sort FROM vpn_node
		WHERE sub_id = ? AND edited = 1`, subID)
	if err == nil {
		for rows.Next() {
			var n Node
			var tls, reality int
			if err := rows.Scan(&n.ID, &n.Name, &n.Proto, &n.Host, &n.Port, &n.Method, &n.Password,
				&n.Username, &n.UUID, &n.AlterID, &n.Security, &n.Flow, &n.Network, &n.Path,
				&n.HostHeader, &n.SNI, &tls, &reality, &n.PublicKey, &n.ShortID, &n.Fingerprint,
				&n.ALPN, &n.Origin, &n.Latency, &n.Sort); err == nil {
				n.TLS, n.Reality = tls != 0, reality != 0
				if n.Origin != "" {
					edits[n.Origin] = n
				}
			}
		}
		rows.Close()
	}
	if _, err := tx.Exec(`DELETE FROM vpn_node WHERE sub_id = ?`, subID); err != nil {
		return err
	}
	for i, n := range nodes {
		tls, reality := 0, 0
		if n.TLS {
			tls = 1
		}
		if n.Reality {
			reality = 1
		}
		edited := 0
		if e, ok := edits[NodeKey(n)]; ok {
			// The edit stands in for the fresh node, under the fresh key.
			name := e.Name
			e.ID, e.SubID, e.Sort, e.Latency = 0, subID, i, -1
			e.Origin, e.Edited = NodeKey(n), true
			e.Name = name
			n = e
			edited = 1
		}
		network := n.Network
		if network == "" {
			network = "tcp"
		}
		if _, err := tx.Exec(`INSERT INTO vpn_node (sub_id, name, proto, host, port, method,
			password, username, uuid, alter_id, security, flow, network, path, host_header, sni,
			tls, reality, public_key, short_id, fingerprint, alpn, edited, origin, latency, sort)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			subID, n.Name, n.Proto, n.Host, n.Port, n.Method, n.Password, n.Username, n.UUID,
			n.AlterID, n.Security, n.Flow, network, n.Path, n.HostHeader, n.SNI, tls, reality,
			n.PublicKey, n.ShortID, n.Fingerprint, n.ALPN, edited, n.Origin, -1, i); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetLatency keeps the measurement on the node.
func (s *Store) SetLatency(id int64, ms int) error {
	_, err := s.db.Exec(`UPDATE vpn_node SET latency = ? WHERE id = ?`, ms, id)
	return err
}

// ---- Settings

func (s *Store) Setting(key, def string) string {
	var v string
	if err := s.db.QueryRow(`SELECT v FROM vpn_setting WHERE k = ?`, key).Scan(&v); err != nil {
		return def
	}
	return v
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO vpn_setting (k, v) VALUES (?, ?)
		ON CONFLICT(k) DO UPDATE SET v = excluded.v`, key, value)
	return err
}

func unix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}
