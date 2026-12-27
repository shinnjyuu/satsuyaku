package main

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/go-sql-driver/mysql"
)

type MySQLStore struct{ db *sql.DB }

const tableOptions = " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci"

var schema = []string{
	`CREATE TABLE IF NOT EXISTS settings (
        k VARCHAR(64) PRIMARY KEY,
        v TEXT NOT NULL,
        updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
    )` + tableOptions,
	`CREATE TABLE IF NOT EXISTS users (
        id BIGINT AUTO_INCREMENT PRIMARY KEY,
        username VARCHAR(64) NOT NULL UNIQUE,
        password_hash VARCHAR(255) NOT NULL,
        token_version BIGINT NOT NULL DEFAULT 0,
        created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
    )` + tableOptions,
	`CREATE TABLE IF NOT EXISTS translations (
        id BIGINT AUTO_INCREMENT PRIMARY KEY,
        user_id BIGINT NOT NULL,
        target_lang VARCHAR(64) NOT NULL,
        source_text TEXT NOT NULL,
        translated_text TEXT NOT NULL,
        created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
        INDEX idx_translations_user_created (user_id, id DESC),
        FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
    )` + tableOptions,
}

func openMySQL(ctx context.Context, dsn string) (*MySQLStore, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, err
	}
	cfg.ParseTime = true
	if cfg.Timeout == 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.ReadTimeout == 0 {
		cfg.ReadTimeout = 30 * time.Second
	}
	if cfg.WriteTimeout == 0 {
		cfg.WriteTimeout = 30 * time.Second
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(20)
	db.SetConnMaxLifetime(5 * time.Minute)
	for _, ddl := range schema {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			db.Close()
			return nil, err
		}
	}
	// Concurrent starts and fresh schemas can both encounter ER_DUP_FIELDNAME.
	if _, err := db.ExecContext(ctx, "ALTER TABLE users ADD COLUMN token_version BIGINT NOT NULL DEFAULT 0"); err != nil {
		var e *mysql.MySQLError
		if !errors.As(err, &e) || e.Number != 1060 {
			db.Close()
			return nil, err
		}
	}
	return &MySQLStore{db}, nil
}

func (s *MySQLStore) APIKey(ctx context.Context) (string, error) {
	var key string
	err := s.db.QueryRowContext(ctx, "SELECT v FROM settings WHERE k='deepseek_api_key'").Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return key, err
}

func (s *MySQLStore) SetAPIKey(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (k,v) VALUES ('deepseek_api_key',?)
        ON DUPLICATE KEY UPDATE v=?`, key, key)
	return err
}

func (s *MySQLStore) Users(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT u.id,u.username,u.created_at,COUNT(t.id)
        FROM users u LEFT JOIN translations t ON t.user_id=u.id
        GROUP BY u.id ORDER BY u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []User{}
	for rows.Next() {
		var u User
		var created time.Time
		if err := rows.Scan(&u.ID, &u.Username, &created, &u.TranslationCount); err != nil {
			return nil, err
		}
		u.CreatedAt = created.Format(time.DateOnly)
		users = append(users, u)
	}
	return users, rows.Err()
}

func lookupError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	return err
}

func (s *MySQLStore) UserByName(ctx context.Context, name string) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx, "SELECT id,username,password_hash,token_version FROM users WHERE username=?", name).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.TokenVersion)
	return u, lookupError(err)
}

func (s *MySQLStore) AccountByID(ctx context.Context, id int64) (Account, error) {
	var a Account
	err := s.db.QueryRowContext(ctx, "SELECT id,username,token_version FROM users WHERE id=?", id).Scan(&a.ID, &a.Username, &a.TokenVersion)
	return a, lookupError(err)
}

func (s *MySQLStore) CreateUser(ctx context.Context, name, hash string) (User, error) {
	now := time.Now().UTC().Truncate(time.Second)
	res, err := s.db.ExecContext(ctx, "INSERT INTO users (username,password_hash,created_at) VALUES (?,?,?)", name, hash, now)
	var e *mysql.MySQLError
	if errors.As(err, &e) && e.Number == 1062 {
		return User{}, errDuplicate
	}
	if err != nil {
		return User{}, err
	}
	id, err := res.LastInsertId()
	return User{Account: Account{ID: id, Username: name}, CreatedAt: now.Format(time.DateOnly)}, err
}

func changed(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return errNotFound
	}
	return err
}

func (s *MySQLStore) ResetPassword(ctx context.Context, id int64, hash string) error {
	return changed(s.db.ExecContext(ctx, "UPDATE users SET password_hash=?, token_version=token_version+1 WHERE id=?", hash, id))
}

func (s *MySQLStore) DeleteUser(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Lock the parent first so concurrent inserts can't race the child delete.
	if err := tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=? FOR UPDATE", id).Scan(&id); err != nil {
		return lookupError(err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM translations WHERE user_id=?", id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM users WHERE id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *MySQLStore) SaveTranslation(ctx context.Context, uid int64, t Translation) (Translation, error) {
	now := time.Now().UTC().Truncate(time.Second)
	res, err := s.db.ExecContext(ctx, `INSERT INTO translations (user_id,target_lang,source_text,translated_text,created_at)
        VALUES (?,?,?,?,?)`, uid, t.TargetLang, t.SourceText, t.TranslatedText, now)
	var e *mysql.MySQLError
	if errors.As(err, &e) && e.Number == 1452 {
		return Translation{}, errNotFound
	}
	if err != nil {
		return Translation{}, err
	}
	t.ID, err = res.LastInsertId()
	t.CreatedAt = now.UnixMilli()
	return t, err
}

func (s *MySQLStore) History(ctx context.Context, uid, beforeID int64, limit int) ([]Translation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,target_lang,source_text,translated_text,created_at
        FROM translations WHERE user_id=? AND (?=0 OR id<?) ORDER BY id DESC LIMIT ?`, uid, beforeID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Translation{}
	for rows.Next() {
		var t Translation
		var created time.Time
		if err := rows.Scan(&t.ID, &t.TargetLang, &t.SourceText, &t.TranslatedText, &created); err != nil {
			return nil, err
		}
		t.CreatedAt = created.UnixMilli()
		items = append(items, t)
	}
	return items, rows.Err()
}

func (s *MySQLStore) DeleteTranslation(ctx context.Context, uid, id int64) error {
	return changed(s.db.ExecContext(ctx, "DELETE FROM translations WHERE user_id=? AND id=?", uid, id))
}
