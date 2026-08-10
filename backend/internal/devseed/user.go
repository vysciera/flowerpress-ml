package devseed

import (
	"errors"
	"fmt"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

const (
	Username = "dev"
	Password = "flowerpress123"
)

// EnsureDevUser makes the development login available without changing an
// existing account. On an empty store the development account becomes the
// initial owner, matching the state produced by first-run registration.
func EnsureDevUser(st *store.Store) (store.User, bool, error) {
	if st == nil {
		return store.User{}, false, errors.New("development user store is nil")
	}

	user, err := st.UserByUsername(Username)
	if err == nil {
		return user, false, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return store.User{}, false, fmt.Errorf("look up development user: %w", err)
	}

	passwordHash, err := auth.HashPassword(Password)
	if err != nil {
		return store.User{}, false, fmt.Errorf("hash development password: %w", err)
	}

	if st.UserCount() == 0 {
		user, err = st.CreateInitialUser(Username, passwordHash, "")
	} else {
		user, err = st.CreateUser(Username, passwordHash, "")
	}
	if err != nil {
		return store.User{}, false, fmt.Errorf("create development user: %w", err)
	}
	return user, true, nil
}
