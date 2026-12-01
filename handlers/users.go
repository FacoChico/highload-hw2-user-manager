package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"

	"hw2-user-manager/models"
	"hw2-user-manager/services"
)

const maxUserBodyBytes = 16 << 10

type usersHandler struct {
	service *services.Users
	log     *slog.Logger
}

func RegisterUsers(router *mux.Router, users *services.Users, log *slog.Logger) {
	handler := usersHandler{service: users, log: log}
	router.HandleFunc("/users", handler.list).Methods(http.MethodGet)
	router.HandleFunc("/users", handler.create).Methods(http.MethodPost)
	router.HandleFunc("/users/{id}", handler.get).Methods(http.MethodGet)
	router.HandleFunc("/users/{id}", handler.update).Methods(http.MethodPut)
	router.HandleFunc("/users/{id}", handler.delete).Methods(http.MethodDelete)
}

func (h usersHandler) list(w http.ResponseWriter, r *http.Request) {
	users, err := h.service.List(r.Context())
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (h usersHandler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	user, err := h.service.Get(r.Context(), id)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h usersHandler) create(w http.ResponseWriter, r *http.Request) {
	input, ok := readUserInput(w, r)
	if !ok {
		return
	}
	user, err := h.service.Create(r.Context(), input)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	w.Header().Set("Location", "/api/users/"+strconv.Itoa(user.ID))
	writeJSON(w, http.StatusCreated, user)
}

func (h usersHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	input, ok := readUserInput(w, r)
	if !ok {
		return
	}
	user, err := h.service.Update(r.Context(), id, input)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h usersHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	if err := h.service.Delete(r.Context(), id); err != nil {
		h.writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func readID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "id must be a positive integer")
		return 0, false
	}
	return id, true
}

func readUserInput(w http.ResponseWriter, r *http.Request) (models.UserInput, bool) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxUserBodyBytes))
	decoder.DisallowUnknownFields()

	var input *models.UserInput
	if err := decoder.Decode(&input); err != nil {
		writeBodyError(w, err)
		return models.UserInput{}, false
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF || input == nil {
		writeBodyError(w, err)
		return models.UserInput{}, false
	}
	return *input, true
}

func writeBodyError(w http.ResponseWriter, err error) {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeError(w, http.StatusRequestEntityTooLarge, "request body is too large")
		return
	}
	writeError(w, http.StatusBadRequest, "expected one JSON object with name and email")
}

func (h usersHandler) writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, models.ErrInvalidName), errors.Is(err, models.ErrInvalidEmail):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, models.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "user not found")
	default:
		h.log.Error("user operation failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
