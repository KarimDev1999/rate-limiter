local key = KEYS[1]
local limit = tonumber(ARGV[1])
local windowMs = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local requested = tonumber(ARGV[4])

local windowStart = redis.call('HGET', key, 'window_start')
local count = redis.call('HGET', key, 'count')

if windowStart == false or (now - tonumber(windowStart)) >= windowMs then
    if requested > limit then
        return {0, 0, windowMs}
    end
    redis.call('HMSET', key, 'window_start', now, 'count', requested)
    redis.call('PEXPIRE', key, windowMs * 2)
    return {1, limit - requested, 0}
end

count = tonumber(count)
if count + requested <= limit then
    count = count + requested
    redis.call('HSET', key, 'count', count)
    return {1, limit - count, 0}
else
    local timeLeft = windowMs - (now - tonumber(windowStart))
    return {0, 0, timeLeft}
end
