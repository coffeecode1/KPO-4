package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
)

// Env берёт настройку из окружения или оставляет значение для локального запуска
func Env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// JSON отправляет ответ с нужным HTTP-статусом
func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

// Error возвращает ошибку в одном формате
func Error(w http.ResponseWriter, status int, message string) {
	JSON(w, status, map[string]string{"error": message})
}

// WithUser проверяет user_id перед вызовом обработчика
func WithUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimSpace(r.URL.Query().Get("user_id")) == "" {
			Error(w, 400, "Укажите user_id")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Request хранит данные для пополнения счёта или создания заказа
type Request struct {
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
}

// Read проверяет сумму
func Read(w http.ResponseWriter, r *http.Request) (Request, bool) {
	var body Request
	decoder := json.NewDecoder(r.Body)
	if decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF || body.Amount <= 0 {
		Error(w, 400, "Сумма должна быть целым положительным числом")
		return Request{}, false
	}
	return body, true
}
