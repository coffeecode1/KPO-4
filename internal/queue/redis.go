package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"

	"KPO-4/internal/api"
)

const (
	Requests = "payment_requests"
	Results  = "payment_results"
	group    = "workers"
)

var ctx = context.Background()
var client = redis.NewClient(&redis.Options{MaxRetries: -1, Addr: api.Env("REDIS_ADDR", "localhost:6379")})

// Start запускает отправку и приём сообщений независимо друг от друга
func Start(db *sql.DB, out, in string, handle func(Event) error) {
	go repeat(func() error { return publish(db, out) })
	go repeat(func() error { return consume(in, handle) })
}

// repeat ждёт при пустой очереди и повторяет попытку после сбоя
func repeat(step func() error) {
	for {
		switch err := step(); err {
		case nil:
		case sql.ErrNoRows, redis.Nil:
			time.Sleep(100 * time.Millisecond)
		default:
			log.Println(err)
			time.Sleep(time.Second)
		}
	}
}

// send добавляет сообщение в поток Redis
func send(stream, body string) error {
	return client.XAdd(ctx, &redis.XAddArgs{Stream: stream, Values: map[string]any{"body": body}}).Err()
}

// consume сначала дочитывает сообщения, которые сервис не успел подтвердить
func consume(stream string, handle func(Event) error) error {
	err := client.XGroupCreateMkStream(ctx, stream, group, "0").Err()
	if err != nil && !strings.HasPrefix(err.Error(), "BUSYGROUP") {
		return err
	}
	id := "0"
	for {
		streams, err := client.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group: group, Consumer: stream, Streams: []string{stream, id}, Count: 1, Block: time.Second,
		}).Result()
		if err == redis.Nil || (err == nil && (len(streams) == 0 || len(streams[0].Messages) == 0)) {
			id = ">"
			continue
		}
		if err != nil {
			return err
		}
		message := streams[0].Messages[0]
		var event Event
		body, _ := message.Values["body"].(string)
		if err := json.Unmarshal([]byte(body), &event); err != nil {
			return err
		}
		if err := handle(event); err != nil {
			return err
		}

		// Подтверждаем сообщение после сохранения изменений в базе данных
		if err := client.XAck(ctx, stream, group, message.ID).Err(); err != nil {
			return err
		}
	}
}
