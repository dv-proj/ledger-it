package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"time"
)

// OpenMemory открывает БД в памяти (для тестов) и применяет миграции тем же кодом, что Open.
// template — образ БД из Serialize (nil — пустая БД). Соединение одно и не закрывается по таймауту:
// иначе драйвер создал бы новую пустую БД. Каждый вызов даёт независимую БД.
func OpenMemory(ctx context.Context, template []byte) (*sql.DB, error) {
	db, err := openMemoryRaw(ctx, template)
	if err != nil {
		return nil, err
	}
	if err = Migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// openMemoryRaw — БД в памяти без миграций.
func openMemoryRaw(ctx context.Context, template []byte) (*sql.DB, error) {
	q := url.Values{}
	for _, p := range []string{"foreign_keys(1)", "busy_timeout(5000)"} {
		q.Add("_pragma", p)
	}
	db, err := sql.Open("sqlite", "file::memory:?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("sqlite open memory: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(time.Duration(0))
	db.SetConnMaxIdleTime(time.Duration(0))
	if template != nil {
		if err = deserialize(ctx, db, template); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	return db, nil
}

// Serialize возвращает образ БД (для шаблона OpenMemory).
func Serialize(ctx context.Context, db *sql.DB) ([]byte, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	var out []byte
	err = conn.Raw(func(dc any) error {
		s, ok := dc.(interface{ Serialize() ([]byte, error) })
		if !ok {
			return errors.New("sqlite driver does not support Serialize")
		}
		var e error
		out, e = s.Serialize()
		return e
	})
	return out, err
}

func deserialize(ctx context.Context, db *sql.DB, img []byte) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(dc any) error {
		d, ok := dc.(interface{ Deserialize([]byte) error })
		if !ok {
			return errors.New("sqlite driver does not support Deserialize")
		}
		return d.Deserialize(img)
	})
}
