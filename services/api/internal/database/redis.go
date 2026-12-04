package database

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisClient wraps go-redis with JSON and job queue helpers.
type RedisClient struct {
	Client *redis.Client
}

// NewRedisClient parses a Redis URL and verifies connectivity.
func NewRedisClient(redisURL string) (*RedisClient, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	client := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		// Return client anyway so readiness checks can report degraded state cleanly
		return &RedisClient{Client: client}, err
	}
	return &RedisClient{Client: client}, nil
}

// SetJSON serializes value as JSON and writes it to key with an optional TTL.
func (r *RedisClient) SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("marshal json: %w", err)
	}
	return r.Client.Set(ctx, key, data, ttl).Err()
}

// GetJSON reads key and unmarshals the JSON value into dest.
func (r *RedisClient) GetJSON(ctx context.Context, key string, dest any) error {
	data, err := r.Client.Get(ctx, key).Bytes()
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

// PublishJob pushes a JSON-encoded job onto a Redis list queue.
func (r *RedisClient) PublishJob(ctx context.Context, queue string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal job payload: %w", err)
	}
	return r.Client.LPush(ctx, queue, data).Err()
}

// Ping checks Redis responsiveness.
func (r *RedisClient) Ping(ctx context.Context) error {
	return r.Client.Ping(ctx).Err()
}

// Del deletes one or more keys.
func (r *RedisClient) Del(ctx context.Context, keys ...string) error {
	return r.Client.Del(ctx, keys...).Err()
}

// Close closes the underlying Redis client.
func (r *RedisClient) Close() error {
	if r.Client != nil {
		return r.Client.Close()
	}
	return nil
}
