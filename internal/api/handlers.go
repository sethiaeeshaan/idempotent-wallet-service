package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/sethiaeeshaan/idempotent-wallet-service/internal/store"
)

type handler struct {
	store *store.Store
}

func decodeBody[T any](w http.ResponseWriter, r *http.Request, allowEmpty bool) (T, error) {
	var zero T
	var body *T
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&body)
	if allowEmpty && errors.Is(err, io.EOF) {
		return zero, nil
	}
	if err != nil {
		var fieldErr *json.UnmarshalTypeError
		if errors.As(err, &fieldErr) && fieldErr.Field == "amount" {
			return zero, store.ErrInvalidAmount
		}
		return zero, errInvalidRequest
	}
	if body == nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		return zero, errInvalidRequest
	}
	return *body, nil
}

func respondInTx[T any](h handler, w http.ResponseWriter, r *http.Request, status int, work func(*store.Tx) (T, error)) {
	var result T
	err := h.store.InTx(r.Context(), func(tx *store.Tx) error {
		var terr error
		result, terr = work(tx)
		return terr
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, status, result)
}

func (h handler) create(w http.ResponseWriter, r *http.Request) {
	if _, err := decodeBody[struct{}](w, r, true); err != nil {
		writeError(w, err)
		return
	}
	respondInTx(h, w, r, http.StatusCreated, func(tx *store.Tx) (store.Account, error) {
		return tx.CreateAccount(r.Context())
	})
}

func (h handler) account(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, errInvalidRequest)
		return
	}
	respondInTx(h, w, r, http.StatusOK, func(tx *store.Tx) (store.Account, error) {
		return tx.GetAccount(r.Context(), id)
	})
}

type depositRequest struct {
	Amount *int64 `json:"amount"`
}

type transferRequest struct {
	From   *int64 `json:"from"`
	To     *int64 `json:"to"`
	Amount *int64 `json:"amount"`
}

func validAmount(amount *int64) bool {
	return amount != nil && *amount > 0 && *amount <= store.MaxAmount
}

func (h handler) deposit(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, errInvalidRequest)
		return
	}
	body, err := decodeBody[depositRequest](w, r, false)
	if err != nil {
		writeError(w, err)
		return
	}
	if !validAmount(body.Amount) {
		writeError(w, store.ErrInvalidAmount)
		return
	}
	respondInTx(h, w, r, http.StatusOK, func(tx *store.Tx) (store.Account, error) {
		return tx.Deposit(r.Context(), id, *body.Amount)
	})
}

func (h handler) transfer(w http.ResponseWriter, r *http.Request) {
	body, err := decodeBody[transferRequest](w, r, false)
	if err != nil {
		writeError(w, err)
		return
	}
	if body.From == nil || body.To == nil {
		writeError(w, errInvalidRequest)
		return
	}
	if !validAmount(body.Amount) {
		writeError(w, store.ErrInvalidAmount)
		return
	}
	if *body.From == *body.To {
		writeError(w, store.ErrSameAccount)
		return
	}
	respondInTx(h, w, r, http.StatusCreated, func(tx *store.Tx) (store.Transfer, error) {
		return tx.Transfer(r.Context(), *body.From, *body.To, *body.Amount)
	})
}

func (h handler) health(w http.ResponseWriter, r *http.Request) {
	if err := h.store.Ping(r.Context()); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
