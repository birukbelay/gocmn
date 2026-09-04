package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	conf "github.com/birukbelay/gocmn/src/config"
	"github.com/birukbelay/gocmn/src/logger"
	"github.com/birukbelay/gocmn/src/provider/db"
)

type RedisService struct {
	RedisClient *redis.Client
	RedisErr    error
}

// Exists implements providers.KeyValServ.
func NewRedis(config *conf.KeyValConfig) (*RedisService, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", config.KVHost, config.KVPort),
		Password: config.KVPassword, // no password set if empty
		DB:       config.KVDbName,   // use default DB
		Username: config.KVUsername,
	})
	if rdb != nil {
		pong, rErr := rdb.Ping(context.Background()).Result()
		if rErr != nil {
			logger.LogError("redis connection error", rErr.Error())
			return &RedisService{RedisClient: rdb, RedisErr: rErr}, rErr
		}
		logger.LogInfo("Redis success", pong)
		return &RedisService{RedisClient: rdb}, nil
	}
	return &RedisService{RedisClient: rdb, RedisErr: fmt.Errorf("redis client is nil")}, fmt.Errorf("redis client is nil")
}
func (r *RedisService) Close() error {
	return r.RedisClient.Close()
}
func (r *RedisService) TestSet() {
	res := r.RedisClient.Set(context.TODO(), "test:1:2:3", time.Now().UnixMilli(), 0)
	if res.Err() != nil {
		logger.LogError("redis set error", res.Err().Error())
		return
	}
	logger.LogInfo("redis set result", res.String())

}

// Exists implements providers.KeyValServ.
func NewKeyValServ(config *conf.KeyValConfig) (db.KeyValServ, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", config.KVHost, config.KVPort),
		Password: config.KVPassword, // no password set if empty
		DB:       config.KVDbName,   // use default DB
		Username: config.KVUsername,
	})
	return &RedisService{RedisClient: rdb}, nil
}

func (r *RedisService) Exists(ctx context.Context, key string) (bool, error) {
	exists, err := r.RedisClient.Exists(ctx, key).Result()
	if err != nil {
		return false, err
	}
	if exists > 0 {
		return true, nil
	}
	return false, nil
}

// Get implements providers.KeyValServ.
func (r *RedisService) Get(ctx context.Context, key string) (value any, exists bool, er error) {
	value, err := r.RedisClient.Get(ctx, key).Result()
	if err == redis.Nil {
		return value, false, nil
	}
	if err != nil {
		return value, false, err
	}
	return value, true, nil
}

// Set implements providers.KeyValServ.
func (r *RedisService) Set(ctx context.Context, key string, val any, expiration time.Duration) error {
	err := r.RedisClient.Set(ctx, key, val, expiration).Err()
	if err != nil {
		return fmt.Errorf("failed to set value: %v", err)
	}
	return nil
}

// GetAndDeleteCtx implements providers.KeyValServ.
func (r *RedisService) GetAndDeleteCtx(ctx context.Context, key string) (any, error) {
	val, err := r.RedisClient.GetDel(ctx, key).Result()
	if err == redis.Nil {
		return nil, fmt.Errorf("key not found: %s", key)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get and delete value: %v", err)
	}
	return val, nil
}

// Delete implements providers.KeyValServ.
func (r *RedisService) Delete(ctx context.Context, key string) error {
	err := r.RedisClient.Del(ctx, key).Err()
	if err != nil {
		return fmt.Errorf("failed to delete value: %v", err)
	}
	return nil
}
