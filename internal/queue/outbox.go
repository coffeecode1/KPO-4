package queue

import (
	"database/sql"
	"encoding/json"
	"log"

	_ "modernc.org/sqlite"
)

// Event передаёт задание на оплату или её результат
type Event struct {
	OrderID int64  `json:"order_id"`
	UserID  string `json:"user_id,omitempty"`
	Amount  int64  `json:"amount,omitempty"`
	Status  string `json:"status,omitempty"`
}

// Open создаёт таблицы сервиса и его очередь исходящих сообщений
func Open(path, schema string) *sql.DB {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		log.Fatal(err)
	}
	// В SQLite одновременно пишет только один запрос
	db.SetMaxOpenConns(1)
	_, err = db.Exec(schema + `
CREATE TABLE IF NOT EXISTS outbox (
 order_id INTEGER PRIMARY KEY,
 body TEXT NOT NULL
);`)
	if err != nil {
		log.Fatal(err)
	}
	return db
}

// Save добавляет событие в ту же транзакцию, что и изменение данных
func Save(tx *sql.Tx, event Event) error {
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO outbox(order_id, body) VALUES (?, ?)", event.OrderID, string(body))
	return err
}

// publish удаляет событие из outbox только после ответа Redis
func publish(db *sql.DB, stream string) error {
	var id int64
	var body string
	err := db.QueryRow("SELECT order_id, body FROM outbox ORDER BY order_id LIMIT 1").Scan(&id, &body)
	if err != nil {
		return err
	}
	if err := send(stream, body); err != nil {
		return err
	}
	_, err = db.Exec("DELETE FROM outbox WHERE order_id = ?", id)
	return err
}
