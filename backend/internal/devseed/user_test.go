package devseed

import (
	"testing"

	"neworigami/internal/auth"
	"neworigami/internal/store"
)

func TestEnsureDevUserCreatesInitialOwnerAndIsIdempotent(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/neworigami.sqlite")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	user, created, err := EnsureDevUser(st)
	if err != nil {
		t.Fatalf("ensure development user: %v", err)
	}
	if !created {
		t.Fatal("expected development user to be created")
	}
	if user.Username != Username {
		t.Fatalf("username = %q, want %q", user.Username, Username)
	}
	if !auth.CheckPassword(user.PasswordHash, Password) {
		t.Fatal("development password does not match seeded hash")
	}
	if st.UserCount() != 1 {
		t.Fatalf("user count = %d, want 1", st.UserCount())
	}

	again, created, err := EnsureDevUser(st)
	if err != nil {
		t.Fatalf("ensure development user again: %v", err)
	}
	if created {
		t.Fatal("second ensure unexpectedly created a user")
	}
	if again.ID != user.ID {
		t.Fatalf("second ensure returned user ID %d, want %d", again.ID, user.ID)
	}
	if st.UserCount() != 1 {
		t.Fatalf("user count after second ensure = %d, want 1", st.UserCount())
	}
}

func TestEnsureDevUserDoesNotReplaceExistingOwner(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/neworigami.sqlite")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	ownerHash, err := auth.HashPassword("existingowner123")
	if err != nil {
		t.Fatalf("hash existing owner password: %v", err)
	}
	owner, err := st.CreateInitialUser("owner", ownerHash, "")
	if err != nil {
		t.Fatalf("create existing owner: %v", err)
	}

	dev, created, err := EnsureDevUser(st)
	if err != nil {
		t.Fatalf("ensure development user: %v", err)
	}
	if !created {
		t.Fatal("expected development user to be added")
	}
	if dev.ID == owner.ID {
		t.Fatal("development user replaced the existing owner")
	}
	if st.UserCount() != 2 {
		t.Fatalf("user count = %d, want 2", st.UserCount())
	}
}
