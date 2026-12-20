package main

import (
	"KPO-4/internal/api"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
)

// прокси передаёт запрос нужному сервису без изменения пути
func proxy(address string) http.Handler {
	u, err := url.Parse(address)
	if err != nil {
		log.Fatal(err)
	}
	return httputil.NewSingleHostReverseProxy(u)
}

// main разделяет запросы к счетам и заказам
func main() {
	orders := proxy(api.Env("ORDERS_URL", "http://localhost:8081"))
	payments := proxy(api.Env("PAYMENTS_URL", "http://localhost:8082"))
	mux := http.NewServeMux()
	mux.Handle("/orders", orders)
	mux.Handle("/orders/{id}", orders)
	mux.Handle("/accounts", payments)
	mux.Handle("/accounts/top-up", payments)
	log.Fatal(http.ListenAndServe(":8080", mux))
}
