package db

import (
	"database/sql"
	"errors"
)

// GetEntityCache 按 (namespace, key) 读取 SQLite 本地通用实体缓存。
func (d *DB) GetEntityCache(namespace, key string) (payload string, authState int, updatedAt int64, ok bool, err error) {
	err = d.sql.QueryRow(
		`SELECT payload, auth_state, updated_at FROM entity_cache WHERE namespace=? AND cache_key=?`,
		namespace, key,
	).Scan(&payload, &authState, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, 0, false, nil
	}
	if err != nil {
		return "", 0, 0, false, err
	}
	return payload, authState, updatedAt, true, nil
}

// PutEntityCache 幂等写入或覆盖 SQLite 本地通用实体缓存。
func (d *DB) PutEntityCache(namespace, key, payload string, authState int) error {
	_, err := d.sql.Exec(
		`INSERT INTO entity_cache(namespace, cache_key, payload, auth_state, updated_at) VALUES(?,?,?,?,?)
ON CONFLICT(namespace, cache_key) DO UPDATE SET payload=excluded.payload, auth_state=excluded.auth_state, updated_at=excluded.updated_at`,
		namespace, key, payload, authState, d.now().Unix(),
	)
	return err
}

// DeleteEntityCache 删除指定实体缓存键。
func (d *DB) DeleteEntityCache(namespace, key string) error {
	_, err := d.sql.Exec(`DELETE FROM entity_cache WHERE namespace=? AND cache_key=?`, namespace, key)
	return err
}

// DeleteEntityCacheByPrefix 删除指定 namespace 下以 keyPrefix 开头的全部缓存条目。
func (d *DB) DeleteEntityCacheByPrefix(namespace, keyPrefix string) error {
	_, err := d.sql.Exec(`DELETE FROM entity_cache WHERE namespace=? AND cache_key LIKE ? ESCAPE '\'`, namespace, escapeLikePrefix(keyPrefix)+"%")
	return err
}

func escapeLikePrefix(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '%' || c == '_' || c == '\\' {
			b = append(b, '\\')
		}
		b = append(b, c)
	}
	return string(b)
}

