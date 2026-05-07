local key = KEYS[1]
local limit = tonumber(ARGV[1])
local windowMs = tonumber(ARGV[2])
local now = tonumber(ARGV[3])
local requested = tonumber(ARGV[4])

local windowStart = redis.call('HGET', key, 'window_start')
local count = redis.call('HGET', key, 'count')
local prevCount = redis.call('HGET', key, 'prev_count')

if windowStart == false or (now - tonumber(windowStart)) >= windowMs then
    -- Roll the window: carry the old count as prev_count only if within two windows.
    -- Beyond that the data is too stale to affect the approximation.
    local oldCount = 0
    if windowStart ~= false then
        local elapsed = now - tonumber(windowStart)
        if elapsed < windowMs * 2 then
            oldCount = tonumber(count) or 0
        end
    end
    if requested > limit then
        return {0, 0, windowMs}
    end
    redis.call('HMSET', key, 'window_start', now, 'count', requested, 'prev_count', oldCount)
    redis.call('PEXPIRE', key, windowMs * 2)
    return {1, limit - requested, 0}
end

count = tonumber(count) or 0
prevCount = tonumber(prevCount) or 0
local elapsed = now - tonumber(windowStart)
local weight = 1.0 - (elapsed / windowMs)
local weightedCount = count + (prevCount * weight)

if weightedCount + requested <= limit then
    redis.call('HSET', key, 'count', count + requested)
    return {1, math.floor(limit - weightedCount - requested), 0}
else
    local timeLeft = windowMs - elapsed
    return {0, 0, timeLeft}
end
