local key = KEYS[1]
local limit = tonumber(ARGV[1])
local refillInterval = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local requested = tonumber(ARGV[4])

local bucket = redis.call('HMGET', key, 'tokens', 'last_refill')
local tokens = tonumber(bucket[1])
local lastRefill = tonumber(bucket[2])

if tokens == nil then
    tokens = limit
    lastRefill = now
end

local elapsed = (now - lastRefill) / 1000
local tokensToAdd = (elapsed / refillInterval) * limit
if tokensToAdd > 0 then
    tokens = math.min(limit, tokens + tokensToAdd)
    lastRefill = now
end

if tokens >= requested then
    tokens = tokens - requested
    redis.call('HMSET', key, 'tokens', tokens, 'last_refill', lastRefill)
    redis.call('PEXPIRE', key, math.ceil(refillInterval * 1000 * 2))
    return {1, math.floor(tokens), 0}
else
    local deficit = requested - tokens
    local waitSec = (deficit / limit) * refillInterval
    return {0, 0, math.ceil(waitSec * 1000)}
end
