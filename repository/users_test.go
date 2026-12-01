package repository

import (
	"sync"
	"testing"

	"hw2-user-manager/models"
)

func TestConcurrentCreatesAssignUniqueIDs(t *testing.T) {
	ctx := t.Context()
	users := NewUsers()
	const count = 64

	var writers sync.WaitGroup
	for range count {
		writers.Go(func() {
			if _, err := users.Create(ctx, models.UserInput{Name: "Anna", Email: "anna@example.com"}); err != nil {
				t.Errorf("create user: %v", err)
			}
		})
	}
	writers.Wait()

	listed, err := users.List(ctx)
	if err != nil || len(listed) != count {
		t.Fatalf("list returned %d users, error %v", len(listed), err)
	}
	for i, user := range listed {
		if user.ID != i+1 {
			t.Fatalf("user at index %d has ID %d", i, user.ID)
		}
	}
}
