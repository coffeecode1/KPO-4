package main

import (
	"database/sql"

	"KPO-4/internal/queue"
)

// pay сохраняет номер заказа, списание и результат оплаты одной транзакцией
func (s service) pay(event queue.Event) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// если номер уже есть в inbox, значит заказ был обработан
	var id int64
	err = tx.QueryRow("INSERT INTO inbox(order_id) VALUES (?) ON CONFLICT DO NOTHING RETURNING order_id", event.OrderID).Scan(&id)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}

	// если счёта нет или денег не хватает, то ни одна строка не изменится
	result, err := tx.Exec(`UPDATE accounts SET balance = balance - ?
WHERE user_id = ? AND balance >= ? AND ? > 0`, event.Amount, event.UserID, event.Amount, event.Amount)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	status := "CANCELLED"
	if count == 1 {
		status = "FINISHED"
	}

	if err := queue.Save(tx, queue.Event{OrderID: id, Status: status}); err != nil {
		return err
	}
	return tx.Commit()
}
