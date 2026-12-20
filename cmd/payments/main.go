package main

import (
	"database/sql"
	"log"
	"math"
	"net/http"

	"KPO-4/internal/api"
	"KPO-4/internal/queue"
)

const schema = `
CREATE TABLE IF NOT EXISTS accounts (
 user_id TEXT PRIMARY KEY,
 balance INTEGER NOT NULL DEFAULT 0 CHECK(balance >= 0)
);

CREATE TABLE IF NOT EXISTS inbox (
 order_id INTEGER PRIMARY KEY
);`

type service struct{ db *sql.DB }

// main запускает работу со счетами и обработку заданий на оплату
func main() {
	s := service{queue.Open(api.Env("DB_PATH", "payments.db"), schema)}
	queue.Start(s.db, queue.Results, queue.Requests, s.pay)
	log.Fatal(http.ListenAndServe(":8082", s.routes()))
}

// routes задаёт что можно делать со счётом
func (s service) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /accounts", s.create)
	mux.HandleFunc("POST /accounts/top-up", s.topUp)
	mux.HandleFunc("GET /accounts", s.balance)
	return api.WithUser(mux)
}

// create открывает 1 счёт на пользователя
func (s service) create(w http.ResponseWriter, r *http.Request) {
	user := r.URL.Query().Get("user_id")
	var balance int64
	err := s.db.QueryRow("INSERT INTO accounts(user_id) VALUES (?) ON CONFLICT DO NOTHING RETURNING balance", user).Scan(&balance)
	switch err {
	case sql.ErrNoRows:
		api.Error(w, 409, "Счёт уже существует")
	case nil:
		api.JSON(w, 201, map[string]int64{"balance": balance})
	default:
		api.Error(w, 500, "Не удалось создать счёт")
	}
}

// topUp прибавляет сумму сразу в базе, чтобы параллельные пополнения не затирали друг друга
func (s service) topUp(w http.ResponseWriter, r *http.Request) {
	body, ok := api.Read(w, r)
	if !ok {
		return
	}
	user := r.URL.Query().Get("user_id")
	var balance int64
	err := s.db.QueryRow(`UPDATE accounts SET balance = balance + ?
WHERE user_id = ? AND balance <= ? RETURNING balance`, body.Amount, user, math.MaxInt64-body.Amount).Scan(&balance)
	if err == sql.ErrNoRows {
		err = s.db.QueryRow("SELECT balance FROM accounts WHERE user_id = ?", user).Scan(&balance)
		if err == nil {
			api.Error(w, 400, "Слишком большая сумма")
			return
		}
	}
	writeBalance(w, balance, err)
}

// balance показывает остаток на счёте
func (s service) balance(w http.ResponseWriter, r *http.Request) {
	var balance int64
	err := s.db.QueryRow("SELECT balance FROM accounts WHERE user_id = ?", r.URL.Query().Get("user_id")).Scan(&balance)
	writeBalance(w, balance, err)
}

// writeBalance возвращает баланс или сообщает об ошибке
func writeBalance(w http.ResponseWriter, balance int64, err error) {
	switch err {
	case sql.ErrNoRows:
		api.Error(w, 404, "Счёт не найден")
	case nil:
		api.JSON(w, 200, map[string]int64{"balance": balance})
	default:
		api.Error(w, 500, "Ошибка при работе со счётом")
	}
}
