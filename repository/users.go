package repository

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"hw2-user-manager/models"
)

type Users struct {
	mutex  sync.RWMutex
	byID   map[int]models.User
	lastID int
}

func NewUsers() *Users {
	return &Users{byID: make(map[int]models.User)}
}

func (r *Users) List(_ context.Context) ([]models.User, error) {
	r.mutex.RLock()
	users := make([]models.User, 0, len(r.byID))
	for _, user := range r.byID {
		users = append(users, user)
	}
	r.mutex.RUnlock()

	slices.SortFunc(users, func(a, b models.User) int { return cmp.Compare(a.ID, b.ID) })
	return users, nil
}

func (r *Users) Get(_ context.Context, id int) (models.User, error) {
	r.mutex.RLock()
	defer r.mutex.RUnlock()
	user, ok := r.byID[id]
	if !ok {
		return models.User{}, models.ErrUserNotFound
	}
	return user, nil
}

func (r *Users) Create(_ context.Context, input models.UserInput) (models.User, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.lastID++
	user := models.User{ID: r.lastID, Name: input.Name, Email: input.Email}
	r.byID[user.ID] = user
	return user, nil
}

func (r *Users) Update(_ context.Context, id int, input models.UserInput) (models.User, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if _, ok := r.byID[id]; !ok {
		return models.User{}, models.ErrUserNotFound
	}
	user := models.User{ID: id, Name: input.Name, Email: input.Email}
	r.byID[id] = user
	return user, nil
}

func (r *Users) Delete(_ context.Context, id int) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if _, ok := r.byID[id]; !ok {
		return models.ErrUserNotFound
	}
	delete(r.byID, id)
	return nil
}
