# Sample Production System Architecture Overview

This document describes the reference distributed microservices topology monitored by IncidentIQ.

## Core Services
- **gateway**: Edge API gateway handling TLS termination, auth header forwarding, and rate limiting.
- **order-service**: Core checkout orchestration service written in Go.
- **payment-service**: Processes charges and refunds; backed by PostgreSQL and Redis idempotency cache.
- **inventory-service**: Manages warehouse stock reservations in PostgreSQL.
- **notification-service**: Asynchronous email/SMS dispatch worker consuming Redis events.
- **user-auth-service**: Validates JWT tokens and session state via Redis.
- **postgres**: Primary transactional database (Tier 1 critical dependency).
- **redis**: Distributed cache and asynchronous job broker.

## Dependency Topology
```
gateway ──► order-service ──► payment-service ──► postgres
   │              │                  │
   │              ├──► inventory-service ──► postgres
   │              └──► notification-service ──► redis
   └──► user-auth-service ──► redis
```

## Service Level Objectives (SLOs)
| Service | Availability SLO | Baseline P95 | Max Error Rate |
|---|---|---|---|
| `gateway` | 99.95% | 120 ms | 0.5% |
| `order-service` | 99.90% | 250 ms | 1.0% |
| `payment-service` | 99.95% | 220 ms | 0.5% |
| `inventory-service` | 99.90% | 180 ms | 1.0% |
| `notification-service` | 99.50% | 400 ms | 2.0% |

## Known Failure Modes
- **PostgreSQL saturation** propagates upstream through `payment-service` and `inventory-service` to `order-service` and `gateway`.
- **Redis eviction storms** degrade `user-auth-service` and `payment-service` simultaneously.
