-- A token bucket. Each request takes one token, and tokens return at a steady
-- rate until the bucket is full. That allows short bursts but limits the
-- average.
--
-- Redis runs a script without interruption, so two servers can't both take the
-- last token.
--
-- KEYS[1] the bucket, ARGV[1] its size, ARGV[2] milliseconds per token
local size = tonumber(ARGV[1])
local refill = tonumber(ARGV[2])

-- Redis's own clock is the same for every server that asks.
local t = redis.call('TIME')
local now = t[1] * 1000 + t[2] / 1000

local bucket = redis.call('HMGET', KEYS[1], 'tokens', 'at')
local tokens = tonumber(bucket[1]) or size
local at = tonumber(bucket[2]) or now
tokens = math.min(size, tokens + math.max(0, now - at) / refill)

local wait = 0
if tokens >= 1 then
  tokens = tokens - 1
else
  wait = math.ceil((1 - tokens) * refill)
end

redis.call('HSET', KEYS[1], 'tokens', tostring(tokens), 'at', string.format('%.3f', now))
-- A bucket that has had time to fill up is the same as no bucket.
redis.call('PEXPIRE', KEYS[1], math.ceil(size * refill))
return wait
