package main

import (
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"KPO-4/internal/queue"
)

// testService создаёт отдельную базу для каждого теста
func testService(t *testing.T) service {
	db := queue.Open(":memory:", schema)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec("INSERT INTO accounts VALUES ('1', 1000)"); err != nil {
		t.Fatal(err)
	}
	return service{db}
}

// checkBalance проверяет остаток после всех операций
func checkBalance(t *testing.T, s service, want int) {
	t.Helper()
	var got int
	if err := s.db.QueryRow("SELECT balance FROM accounts WHERE user_id = '1'").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("Баланс %d, ожидали %d", got, want)
	}
}

// TestParallel проверяет одновременные пополнения
func TestParallel(t *testing.T) {
	s := testService(t)
	handler := s.routes()
	var wg sync.WaitGroup
	for i := int64(1); i <= 20; i++ {
		event := queue.Event{OrderID: i, UserID: "1", Amount: 30}
		for range 2 {
			wg.Go(func() {
				if err := s.pay(event); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Go(func() {
			req := httptest.NewRequest("POST", "/accounts/top-up?user_id=1", strings.NewReader(`{"amount":10}`))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != 200 {
				t.Error(w.Body.String())
			}
		})
	}
	wg.Wait()
	checkBalance(t, s, 1000+20*10-20*30)
}

// TestCancelled проверяет что надо отказывать при нехватке денег или если вообще нет счета
func TestCancelled(t *testing.T) {
	s := testService(t)
	for _, event := range []queue.Event{{OrderID: 1, UserID: "2", Amount: 100}, {OrderID: 2, UserID: "1", Amount: 1001}} {
		if err := s.pay(event); err != nil {
			t.Fatal(err)
		}
		var status string
		err := s.db.QueryRow("SELECT json_extract(body, '$.status') FROM outbox WHERE order_id = ?", event.OrderID).Scan(&status)
		if err != nil || status != "CANCELLED" {
			t.Fatal(status, err)
		}
	}
	checkBalance(t, s, 1000)
}

// TestRollback - если запись не удалась то и списывать не надо
func TestRollback(t *testing.T) {
	s := testService(t)
	event := queue.Event{OrderID: 1, UserID: "1", Amount: 300}
	if _, err := s.db.Exec("INSERT INTO outbox VALUES (1, '{}')"); err != nil {
		t.Fatal(err)
	}
	if s.pay(event) == nil {
		t.Fatal("Ожидали ошибку записи в outbox")
	}
	checkBalance(t, s, 1000)
	if _, err := s.db.Exec("DELETE FROM outbox"); err != nil {
		t.Fatal(err)
	}
	if err := s.pay(event); err != nil {
		t.Fatal(err)
	}
	checkBalance(t, s, 700)
}
