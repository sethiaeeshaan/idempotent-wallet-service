package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/sethiaeeshaan/idempotent-wallet-service/internal/store"
)

var errInvalidRequest = errors.New("invalid request")

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("write response", "error", err)
	}
}

func writeProblem(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errInvalidKey):
		writeProblem(w, http.StatusBadRequest, "invalid_idempotency_key", "provide one idempotency key of 1 to 255 characters")
	case errors.Is(err, store.ErrKeyReused):
		writeProblem(w, http.StatusUnprocessableEntity, "idempotency_key_reused", "idempotency key already used for another request")
	case errors.Is(err, errInvalidRequest):
		writeProblem(w, http.StatusBadRequest, "invalid_request", "invalid request")
	case errors.Is(err, store.ErrInvalidAmount):
		writeProblem(w, http.StatusBadRequest, "invalid_amount", "amount must be a positive integer within the operation limit")
	case errors.Is(err, store.ErrSameAccount):
		writeProblem(w, http.StatusBadRequest, "same_account", "sender and recipient must be different accounts")
	case errors.Is(err, store.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "account_not_found", "account not found")
	case errors.Is(err, store.ErrInsufficientFunds):
		writeProblem(w, http.StatusUnprocessableEntity, "insufficient_funds", "sender has insufficient funds")
	default:
		slog.Error("wallet request failed", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal", "internal server error")
	}
}
