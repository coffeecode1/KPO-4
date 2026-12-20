package main

import (
	"database/sql"
	"log"
	"net/http"
	"strconv"

	"KPO-4/internal/api"
	"KPO-4/internal/queue"
)

const schema = `
CREATE TABLE IF NOT EXISTS orders (
 id INTEGER PRIMARY KEY,
 user_id TEXT NOT NULL,
 amount INTEGER NOT NULL,
 description TEXT NOT NULL,
 status TEXT NOT NULL
);`

// order хранит заказ и статус оплаты
type Order struct {
	ID          int64  `json:"id"`
	UserID      string `json:"user_id"`
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

type service struct{ db *sql.DB }

// main обрабатывает заказы и принимает резы оплаты
func main() {
	s := service{queue.Open(api.Env("DB_PATH", "orders.db"), schema)}
	queue.Start(s.db, queue.Requests, queue.Results, s.finish)
	log.Fatal(http.ListenAndServe(":8081", s.routes()))
}

// routes говорит что клиент может делать с заказом
func (s service) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", s.create)
	mux.HandleFunc("GET /orders", s.list)
	mux.HandleFunc("GET /orders/{id}", s.status)
	return api.WithUser(mux)
}

// create возвращает новый заказ даже до оплаты
func (s service) create(w http.ResponseWriter, r *http.Request) {
	body, ok := api.Read(w, r)
	if !ok {
		return
	}
	order := Order{UserID: r.URL.Query().Get("user_id"), Amount: body.Amount, Description: body.Description, Status: "NEW"}
	if err := s.save(&order); err != nil {
		api.Error(w, 500, "Не получилось создать заказ")
		return
	}
	api.JSON(w, 201, order)
}

// save сохраняет заказ и задание на оплату одной транзакцией
func (s service) save(order *Order) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	err = tx.QueryRow(`INSERT INTO orders(user_id, amount, description, status)
VALUES (?, ?, ?, ?) RETURNING id`, order.UserID, order.Amount, order.Description, order.Status).Scan(&order.ID)
	if err != nil {
		return err
	}
	err = queue.Save(tx, queue.Event{OrderID: order.ID, UserID: order.UserID, Amount: order.Amount})
	if err != nil {
		return err
	}
	return tx.Commit()
}

// finish меняет статус только у нового заказа
func (s service) finish(event queue.Event) error {
	_, err := s.db.Exec("UPDATE orders SET status = ? WHERE id = ? AND status = 'NEW'", event.Status, event.OrderID)
	return err
}

// list показывает заказы текущего пользователя
func (s service) list(w http.ResponseWriter, r *http.Request) {
	user := r.URL.Query().Get("user_id")
	rows, err := s.db.Query("SELECT id, amount, description, status FROM orders WHERE user_id = ? ORDER BY id", user)
	if err != nil {
		api.Error(w, 500, "Не удалось получить заказы")
		return
	}
	defer rows.Close()
	orders := []Order{}
	for rows.Next() {
		order := Order{UserID: user}
		if err := rows.Scan(&order.ID, &order.Amount, &order.Description, &order.Status); err != nil {
			api.Error(w, 500, "Не удалось прочитать заказ")
			return
		}
		orders = append(orders, order)
	}
	if rows.Err() != nil {
		api.Error(w, 500, "Не удалось получить заказы")
		return
	}
	api.JSON(w, 200, orders)
}

// status проверяет, что заказ принадлежит определенному пользователю
func (s service) status(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		api.Error(w, 400, "Некорректный номер заказа")
		return
	}
	var status string
	err = s.db.QueryRow("SELECT status FROM orders WHERE id = ? AND user_id = ?", id, r.URL.Query().Get("user_id")).Scan(&status)
	switch err {
	case sql.ErrNoRows:
		api.Error(w, 404, "Заказ не найден")
	case nil:
		api.JSON(w, 200, map[string]string{"status": status})
	default:
		api.Error(w, 500, "Не удалось получить статус")
	}
}
