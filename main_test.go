package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/time/rate"

	"hw2-user-manager/metrics"
	"hw2-user-manager/models"
	"hw2-user-manager/repository"
	"hw2-user-manager/services"
)

type collectedChanges []models.UserChange

func (events *collectedChanges) Publish(event models.UserChange) {
	*events = append(*events, event)
}

func TestUserLifecycle(t *testing.T) {
	var events collectedChanges
	router := testRouter(&events, rate.NewLimiter(rate.Inf, 100))

	call := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		response := request(router, method, path, body)
		if response.Code != status {
			t.Fatalf("%s %s got status %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		return response
	}

	call(http.MethodPost, "/api/users", `{"name":"Anna","email":"invalid"}`, http.StatusBadRequest)
	call(http.MethodPost, "/api/users", `{"name":"Anna","email":"anna@example.com"}{}`, http.StatusBadRequest)
	call(http.MethodPost, "/api/users", strings.Repeat(" ", 20<<10), http.StatusRequestEntityTooLarge)

	created := call(http.MethodPost, "/api/users", `{"name":" Anna ","email":"anna@example.com"}`, http.StatusCreated)
	var user models.User
	if err := json.Unmarshal(created.Body.Bytes(), &user); err != nil {
		t.Fatal(err)
	}
	if user.ID != 1 || user.Name != "Anna" {
		t.Fatalf("unexpected created user: %+v", user)
	}
	path := fmt.Sprintf("/api/users/%d", user.ID)
	if location := created.Header().Get("Location"); location != path {
		t.Fatalf("Location = %q, want %q", location, path)
	}

	listed := call(http.MethodGet, "/api/users", "", http.StatusOK)
	if !strings.HasPrefix(listed.Body.String(), `[{"id":1,`) {
		t.Fatalf("unexpected user list: %s", listed.Body)
	}
	call(http.MethodGet, path, "", http.StatusOK)
	call(http.MethodGet, "/api/users/invalid", "", http.StatusBadRequest)
	updated := call(http.MethodPut, path, `{"name":"Anna Petrova","email":"anna.p@example.com"}`, http.StatusOK)
	if !strings.Contains(updated.Body.String(), `"email":"anna.p@example.com"`) {
		t.Fatalf("unexpected updated user: %s", updated.Body)
	}
	call(http.MethodDelete, path, "", http.StatusNoContent)
	call(http.MethodGet, path, "", http.StatusNotFound)
	call(http.MethodDelete, path, "", http.StatusNotFound)

	wantActions := []string{"CREATE", "UPDATE", "DELETE"}
	if len(events) != len(wantActions) {
		t.Fatalf("unexpected audit events: %+v", events)
	}
	eventIDs := make(map[string]bool)
	for i, action := range wantActions {
		event := events[i]
		if event.Action != action || event.UserID != user.ID || event.ID == "" || eventIDs[event.ID] || event.OccurredAt.IsZero() {
			t.Fatalf("unexpected audit event for %s: %+v", action, event)
		}
		eventIDs[event.ID] = true
	}
}

func TestRateLimitCountsRejectedRequests(t *testing.T) {
	var events collectedChanges
	router := testRouter(&events, rate.NewLimiter(0, 1))

	first := request(router, http.MethodGet, "/api/users", "")
	rejected := request(router, http.MethodGet, "/api/users", "")
	scrape := request(router, http.MethodGet, "/metrics", "")

	if first.Code != http.StatusOK || rejected.Code != http.StatusTooManyRequests || scrape.Code != http.StatusOK {
		t.Fatalf("statuses: first=%d rejected=%d metrics=%d", first.Code, rejected.Code, scrape.Code)
	}
	want := `http_requests_total{endpoint="/api/users",method="GET",status="429"} 1`
	if !strings.Contains(scrape.Body.String(), want+"\n") {
		t.Fatalf("missing counter %q in /metrics", want)
	}
}

func request(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	router.ServeHTTP(response, req)
	return response
}

func testRouter(events *collectedChanges, limiter *rate.Limiter) http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	users := services.NewUsers(repository.NewUsers(), events)
	return newRouter(users, log, metrics.New(), limiter)
}
