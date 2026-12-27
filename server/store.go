package main

import (
	"context"
	"errors"
)

var (
	errNotFound  = errors.New("not found")
	errDuplicate = errors.New("username already exists")
)

type Account struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	TokenVersion int64  `json:"-"`
}

type User struct {
	Account
	PasswordHash     string `json:"-"`
	CreatedAt        string `json:"created_at"`
	TranslationCount int64  `json:"translation_count"`
}

// Only text and metadata cross the storage boundary.
type Translation struct {
	ID             int64  `json:"id"`
	TargetLang     string `json:"target_lang"`
	SourceText     string `json:"source_text"`
	TranslatedText string `json:"translated_text"`
	CreatedAt      int64  `json:"created_at"`
}

type Store interface {
	APIKey(context.Context) (string, error)
	SetAPIKey(context.Context, string) error
	Users(context.Context) ([]User, error)
	UserByName(context.Context, string) (User, error)
	AccountByID(context.Context, int64) (Account, error)
	CreateUser(ctx context.Context, name, hash string) (User, error)
	ResetPassword(ctx context.Context, id int64, hash string) error
	DeleteUser(context.Context, int64) error
	SaveTranslation(context.Context, int64, Translation) (Translation, error)
	History(ctx context.Context, uid, beforeID int64, limit int) ([]Translation, error)
	DeleteTranslation(ctx context.Context, uid, id int64) error
}
