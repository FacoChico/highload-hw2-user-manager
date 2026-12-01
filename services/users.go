package services

import (
	"context"
	"crypto/rand"
	"time"

	"hw2-user-manager/models"
)

type UserRepository interface {
	List(context.Context) ([]models.User, error)
	Get(context.Context, int) (models.User, error)
	Create(context.Context, models.UserInput) (models.User, error)
	Update(context.Context, int, models.UserInput) (models.User, error)
	Delete(context.Context, int) error
}

type UserChangePublisher interface {
	Publish(models.UserChange)
}

type Users struct {
	repository UserRepository
	changes    UserChangePublisher
}

func NewUsers(repository UserRepository, changes UserChangePublisher) *Users {
	return &Users{repository: repository, changes: changes}
}

func (s *Users) List(ctx context.Context) ([]models.User, error) {
	return s.repository.List(ctx)
}

func (s *Users) Get(ctx context.Context, id int) (models.User, error) {
	return s.repository.Get(ctx, id)
}

func (s *Users) Create(ctx context.Context, input models.UserInput) (models.User, error) {
	input, err := input.Validate()
	if err != nil {
		return models.User{}, err
	}

	user, err := s.repository.Create(ctx, input)
	if err != nil {
		return models.User{}, err
	}

	s.publishChange("CREATE", user.ID)
	return user, nil
}

func (s *Users) Update(ctx context.Context, id int, input models.UserInput) (models.User, error) {
	input, err := input.Validate()
	if err != nil {
		return models.User{}, err
	}

	user, err := s.repository.Update(ctx, id, input)
	if err != nil {
		return models.User{}, err
	}

	s.publishChange("UPDATE", user.ID)
	return user, nil
}

func (s *Users) Delete(ctx context.Context, id int) error {
	if err := s.repository.Delete(ctx, id); err != nil {
		return err
	}
	s.publishChange("DELETE", id)
	return nil
}

func (s *Users) publishChange(action string, id int) {
	s.changes.Publish(models.UserChange{
		ID:         rand.Text(),
		Action:     action,
		UserID:     id,
		OccurredAt: time.Now().UTC(),
	})
}
