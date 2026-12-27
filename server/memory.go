package main

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"
)

type InMemoryStore struct {
	mu                        sync.Mutex
	key                       string
	nextUser, nextTranslation int64
	users                     map[int64]User
	history                   map[int64][]Translation
}

func NewInMemoryStore() *InMemoryStore {
	return &InMemoryStore{users: make(map[int64]User), history: make(map[int64][]Translation)}
}

func (s *InMemoryStore) APIKey(context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.key, nil
}

func (s *InMemoryStore) SetAPIKey(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.key = key
	return nil
}

func (s *InMemoryStore) Users(context.Context) ([]User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	users := make([]User, 0, len(s.users))
	for _, u := range s.users {
		u.TranslationCount = int64(len(s.history[u.ID]))
		u.PasswordHash = ""
		users = append(users, u)
	}
	slices.SortFunc(users, func(a, b User) int { return cmp.Compare(a.ID, b.ID) })
	return users, nil
}

func (s *InMemoryStore) find(name string) (User, error) {
	for _, u := range s.users {
		if strings.EqualFold(u.Username, name) {
			return u, nil
		}
	}
	return User{}, errNotFound
}

func (s *InMemoryStore) UserByName(_ context.Context, name string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.find(name)
}

func (s *InMemoryStore) AccountByID(_ context.Context, id int64) (Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return Account{}, errNotFound
	}
	return u.Account, nil
}

func (s *InMemoryStore) CreateUser(_ context.Context, name, hash string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.find(name); err == nil {
		return User{}, errDuplicate
	}
	s.nextUser++
	u := User{Account: Account{ID: s.nextUser, Username: name}, PasswordHash: hash, CreatedAt: time.Now().UTC().Format(time.DateOnly)}
	s.users[u.ID] = u
	return u, nil
}

func (s *InMemoryStore) ResetPassword(_ context.Context, id int64, hash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	if !ok {
		return errNotFound
	}
	u.PasswordHash = hash
	u.TokenVersion++
	s.users[id] = u
	return nil
}

func (s *InMemoryStore) DeleteUser(_ context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[id]; !ok {
		return errNotFound
	}
	delete(s.history, id)
	delete(s.users, id)
	return nil
}

func (s *InMemoryStore) SaveTranslation(_ context.Context, uid int64, t Translation) (Translation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[uid]; !ok {
		return Translation{}, errNotFound
	}
	s.nextTranslation++
	t.ID, t.CreatedAt = s.nextTranslation, time.Now().UnixMilli()
	s.history[uid] = append(s.history[uid], t)
	return t, nil
}

func (s *InMemoryStore) History(_ context.Context, uid, beforeID int64, limit int) ([]Translation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := s.history[uid]
	if beforeID > 0 {
		i, _ := slices.BinarySearchFunc(records, beforeID, func(t Translation, id int64) int { return cmp.Compare(t.ID, id) })
		records = records[:i]
	}
	items := append([]Translation{}, records[max(0, len(records)-limit):]...)
	slices.Reverse(items)
	return items, nil
}

func (s *InMemoryStore) DeleteTranslation(_ context.Context, uid, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := s.history[uid]
	for i, t := range records {
		if t.ID == id {
			s.history[uid] = slices.Delete(records, i, i+1)
			return nil
		}
	}
	return errNotFound
}
