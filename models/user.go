package models

import (
	"errors"
	"net/mail"
	"strings"
	"time"
)

var (
	ErrUserNotFound = errors.New("user not found")
	ErrInvalidName  = errors.New("name is required")
	ErrInvalidEmail = errors.New("email must be a valid email address")
)

type User struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type UserInput struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (input UserInput) Validate() (UserInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.TrimSpace(input.Email)
	if input.Name == "" {
		return UserInput{}, ErrInvalidName
	}

	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email {
		return UserInput{}, ErrInvalidEmail
	}

	return input, nil
}

type UserChange struct {
	ID         string    `json:"event_id"`
	Action     string    `json:"action"`
	UserID     int       `json:"user_id"`
	OccurredAt time.Time `json:"occurred_at"`
}
