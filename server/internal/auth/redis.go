package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"
)

const consumeIPTokenScript = `
local capacity = 600
local refill_per_second = 30
local now_parts = redis.call('TIME')
local now_ms = tonumber(now_parts[1]) * 1000 + math.floor(tonumber(now_parts[2]) / 1000)
local tokens = tonumber(redis.call('HGET', KEYS[1], 'tokens'))
local updated_ms = tonumber(redis.call('HGET', KEYS[1], 'updated_ms'))
if tokens == nil or updated_ms == nil then
  tokens = capacity
else
  tokens = math.min(capacity, tokens + math.max(0, now_ms - updated_ms) * refill_per_second / 1000)
end
if tokens < 1 then
  local retry_ms = math.ceil((1 - tokens) * 1000 / refill_per_second)
  redis.call('HSET', KEYS[1], 'tokens', tokens, 'updated_ms', now_ms)
  redis.call('PEXPIRE', KEYS[1], 60000)
  return {0, retry_ms}
end
tokens = tokens - 1
redis.call('HSET', KEYS[1], 'tokens', tokens, 'updated_ms', now_ms)
redis.call('PEXPIRE', KEYS[1], 60000)
return {1, 0}
`

const beginAccountAttemptScript = `
local now_parts = redis.call('TIME')
local now_ms = tonumber(now_parts[1]) * 1000 + math.floor(tonumber(now_parts[2]) / 1000)
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now_ms - 600000)
local count = redis.call('ZCARD', KEYS[1])
local delays = {2000, 4000, 8000, 16000, 30000}
local delay_ms = 0
if count >= 5 then
  local index = math.min(count - 4, #delays)
  delay_ms = delays[index]
end
redis.call('ZADD', KEYS[1], now_ms, tostring(now_ms) .. ':' .. ARGV[1])
redis.call('ZREMRANGEBYRANK', KEYS[1], 0, -65)
redis.call('PEXPIRE', KEYS[1], 600000)
return delay_ms
`

func (s *Service) consumeIPToken(ctx context.Context, hashedIP string) (bool, time.Duration, error) {
	result, err := s.redis.Eval(ctx, consumeIPTokenScript, []string{"qracon:auth:ip:" + hashedIP}).Slice()
	if err != nil {
		return false, 0, err
	}
	if len(result) != 2 {
		return false, 0, errors.New("unexpected Redis rate-limit result")
	}
	allowed, err := redisInteger(result[0])
	if err != nil {
		return false, 0, err
	}
	retryMilliseconds, err := redisInteger(result[1])
	if err != nil {
		return false, 0, err
	}
	return allowed == 1, time.Duration(retryMilliseconds) * time.Millisecond, nil
}

func (s *Service) beginAccountAttempt(ctx context.Context, hashedTicket, attemptID string) (time.Duration, error) {
	delayMilliseconds, err := s.redis.Eval(
		ctx,
		beginAccountAttemptScript,
		[]string{"qracon:auth:account:" + hashedTicket},
		attemptID,
	).Int64()
	if err != nil {
		return 0, err
	}
	return time.Duration(delayMilliseconds) * time.Millisecond, nil
}

func (s *Service) resetAccountAttempts(ctx context.Context, hashedTicket string) error {
	return s.redis.Del(ctx, "qracon:auth:account:"+hashedTicket).Err()
}

func redisInteger(value any) (int64, error) {
	switch value := value.(type) {
	case int64:
		return value, nil
	case int:
		return int64(value), nil
	case string:
		return strconv.ParseInt(value, 10, 64)
	default:
		return 0, fmt.Errorf("unexpected Redis integer type %T", value)
	}
}
