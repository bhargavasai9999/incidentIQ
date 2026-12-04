# Postmortem: Payment & Order Cascade Failure (INC-2024-002)

**Date**: 2024-03-22  
**Duration**: 23 minutes (09:12 UTC – 09:35 UTC)  
**Severity**: Critical  
**Affected Services**: `redis`, `payment-service`, `order-service`, `gateway`

## Summary
Redis memory eviction under an uncached key explosion caused repeated cache misses in `payment-service`, overloading PostgreSQL and causing synchronous HTTP timeouts in `order-service` and `gateway`.

## Timeline
- **09:12 UTC**: Redis `evicted_keys` spiked after a batch worker wrote un-TTL'd keys.
- **09:14 UTC**: `payment-service` cache hit rate dropped from 96% to 18%.
- **09:16 UTC**: `payment-service` P95 latency exceeded 1,900ms; `order-service` 502 error rate reached 14%.
- **09:24 UTC**: Flushed runaway batch prefix and enabled circuit breaker fallback on `order-service`.
- **09:35 UTC**: Cache hit ratio recovered to 94% and checkout traffic stabilized.

## Root Cause
Unbounded cache key writes evicted hot payment session keys, triggering a cache-miss storm and cascading downstream timeouts without circuit breaking.

## Action Items
- Enforce mandatory TTLs on all Redis keys written by background jobs.
- Add circuit breakers and 2s request deadlines between `order-service` and `payment-service`.
