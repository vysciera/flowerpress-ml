package store

import (
	"path/filepath"
	"strings"
	"time"
)

func (s *Store) CreateInitialUser(username, passwordHash, recoveryHash string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.database.Users) > 0 {
		return User{}, ErrSetupClosed
	}
	now := time.Now().UTC()
	u := User{ID: s.database.NextUserID, Username: username, PasswordHash: passwordHash, RecoveryKeyHash: recoveryHash, SessionVersion: 1, CreatedAt: now, UpdatedAt: now}
	s.database.NextUserID++
	s.database.Users = append(s.database.Users, u)
	if err := s.persistUserLocked(u.ID); err != nil {
		return User{}, err
	}
	return u, nil
}

func (s *Store) CreateUser(username, passwordHash, recoveryHash string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.database.Users {
		if strings.EqualFold(u.Username, username) {
			return User{}, ErrUsernameTaken
		}
	}
	now := time.Now().UTC()
	u := User{ID: s.database.NextUserID, Username: username, PasswordHash: passwordHash, RecoveryKeyHash: recoveryHash, SessionVersion: 1, CreatedAt: now, UpdatedAt: now}
	s.database.NextUserID++
	s.database.Users = append(s.database.Users, u)
	if err := s.persistUserLocked(u.ID); err != nil {
		return User{}, err
	}
	return u, nil
}

func (s *Store) UserByUsername(username string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.database.Users {
		if strings.EqualFold(u.Username, username) {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}
func (s *Store) UserByID(id int64) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.database.Users {
		if u.ID == id {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

func (s *Store) UpdateUsername(id int64, username string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.database.Users {
		if u.ID != id && strings.EqualFold(u.Username, username) {
			return User{}, ErrUsernameTaken
		}
	}
	for i := range s.database.Users {
		if s.database.Users[i].ID == id {
			s.database.Users[i].Username = username
			s.database.Users[i].UpdatedAt = time.Now().UTC()
			if err := s.persistUserLocked(id); err != nil {
				return User{}, err
			}
			return s.database.Users[i], nil
		}
	}
	return User{}, ErrNotFound
}

func (s *Store) FirstUser() (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.database.Users) == 0 {
		return User{}, ErrNotFound
	}
	return s.database.Users[0], nil
}

func (s *Store) UpdateAvatarPath(id int64, avatarPath string) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	avatarPath = filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(avatarPath), "/"))
	for i := range s.database.Users {
		if s.database.Users[i].ID != id {
			continue
		}
		s.database.Users[i].AvatarPath = avatarPath
		s.database.Users[i].UpdatedAt = time.Now().UTC()
		if err := s.persistUserLocked(id); err != nil {
			return User{}, err
		}
		return s.database.Users[i], nil
	}
	return User{}, ErrNotFound
}

func (s *Store) UpdatePasswordRecovery(id int64, passwordHash, recoveryHash string, invalidateSessions bool) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.database.Users {
		if s.database.Users[i].ID == id {
			u := &s.database.Users[i]
			if passwordHash != "" {
				u.PasswordHash = passwordHash
			}
			if recoveryHash != "" {
				u.RecoveryKeyHash = recoveryHash
			}
			if invalidateSessions {
				u.SessionVersion++
			}
			u.UpdatedAt = time.Now().UTC()
			if err := s.persistUserLocked(id); err != nil {
				return User{}, err
			}
			return *u, nil
		}
	}
	return User{}, ErrNotFound
}

func (s *Store) DeleteUser(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, u := range s.database.Users {
		if u.ID == id {
			s.database.Users = append(s.database.Users[:i], s.database.Users[i+1:]...)
			return s.persistUserLocked(id)
		}
	}
	return ErrNotFound
}
