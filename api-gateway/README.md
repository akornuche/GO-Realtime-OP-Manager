# API Gateway - Unified Enterprise API Gateway

Enterprise-grade API Gateway providing unified access to all Real-Time Operations Platform services with authentication, rate limiting, circuit breaking, and comprehensive observability.

## Table of Contents

- [Overview](#overview)
- [Features](#features)
- [Architecture](#architecture)
- [Quick Start](#quick-start)
- [API Documentation](#api-documentation)
- [Configuration](#configuration)
- [Metrics](#metrics)
- [Security](#security)
- [Development](#development)

## Overview

The API Gateway is Phase 4 (final phase) of the Enterprise Real-Time Operations Platform. It provides:

- **Unified API Entry Point** for all backend services
- **Authentication & Authorization** with JWT and API keys
- **Rate Limiting** with Redis-backed token bucket algorithm
- **Circuit Breaker** for backend service protection
- **WebSocket Proxying** for real-time connections
- **Request/Response Logging** with distributed tracing
- **Health Check Aggregation** across all services
- **CORS Support** for browser-based clients

## Features

### ✅ Authentication & Authorization
- **JWT Tokens**: Secure authentication with configurable expiration
- **API Keys**: Long-lived credentials for service-to-service communication
- **User Context**: Propagate authenticated user through request chain
- **Demo Credentials**: Built-in test user for development

### ✅ Rate Limiting
- **Token Bucket Algorithm**: Smooth rate limiting with burst support
- **Per-User Limits**: Different quotas based on user identity
- **Per-IP Fallback**: Rate limit unauthenticated requests by IP
- **Redis Storage**: Distributed rate limiting across multiple gateway instances
- **In-Memory Fallback**: Continue operation if Redis is unavailable

### ✅ Service Proxying
- **HTTP Proxying**: Forward REST API requests to backend services
- **WebSocket Proxying**: Bidirectional WebSocket message forwarding
- **Circuit Breaker**: Automatic failure detection and recovery
- **Connection Pooling**: Efficient HTTP client with configurable limits
- **Header Forwarding**: Preserve trace IDs and forwarding headers

### ✅ Observability
- **Structured Logging**: JSON logs with full context
- **Prometheus Metrics**: 15+ metrics for monitoring
- **Distributed Tracing**: Trace ID propagation across all services
- **Health Checks**: Aggregate health from all backend services

### ✅ API Versioning
- **v1 Routes**: Stable API under `/api/v1` prefix
- **Backward Compatibility**: Support multiple API versions simultaneously
- **Deprecation Path**: Smooth migration between versions

## Architecture

### System Design

```
┌─────────────────────────────────────────────────────────────┐
│                    API Gateway (Phase 4)                     │
│                                                               │
│  ┌────────────────────────────────────────────────────────┐  │
│  │               Middleware Layer                          │  │
│  │  • CORS • Logging • Recovery • Trace ID                 │  │
│  └────────────────────────────────────────────────────────┘  │
│                          ↓                                    │
│  ┌────────────────────────────────────────────────────────┐  │
│  │           Authentication Middleware                     │  │
│  │  • JWT Validation • API Key Check                       │  │
│  └────────────────────────────────────────────────────────┘  │
│                          ↓                                    │
│  ┌────────────────────────────────────────────────────────┐  │
│  │            Rate Limiting Middleware                     │  │
│  │  • Token Bucket • Redis/In-Memory                       │  │
│  └────────────────────────────────────────────────────────┘  │
│                          ↓                                    │
│  ┌────────────────────────────────────────────────────────┐  │
│  │               Service Proxy Layer                       │  │
│  │  • HTTP Proxy • WebSocket Proxy                         │  │
│  │  • Circuit Breaker • Connection Pooling                 │  │
│  └────────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────┘
         │                    │                    │
         ↓                    ↓                    ↓
┌──────────────┐  ┌────────────────┐  ┌──────────────────┐
│ Task Queue   │  │ Event Engine   │  │ WebSocket Server │
│  (Phase 1)   │  │   (Phase 2)    │  │    (Phase 3)     │
└──────────────┘  └────────────────┘  └──────────────────┘
```

### Request Flow

```
1. Client Request
   POST /api/v1/events
   Authorization: Bearer <JWT>
   
2. Middleware Chain
   CORS → Logging → Recovery → Auth → Rate Limit
   
3. Service Routing
   /api/v1/events → Event Engine (Phase 2)
   /api/v1/jobs   → Task Queue (Phase 1)
   /api/v1/ws     → WebSocket Server (Phase 3)
   
4. Proxy Layer
   Circuit Breaker Check → HTTP Proxy → Backend Service
   
5. Response
   Backend → Copy Response → Client
   (with trace ID, request ID, rate limit headers)
```

## Quick Start

### Using Docker Compose

```bash
cd api-gateway
docker-compose up
```

**Services started:**
- API Gateway: `http://localhost:8080`
- Metrics: `http://localhost:9090/metrics`
- Redis: `localhost:6379`

### Full Stack (All 4 Phases)

```bash
# Create shared network
docker network create realtime-ops

# Start all services
docker-compose -f full-stack-compose.yml up
```

### Manual Build

```bash
# Install dependencies
go mod download

# Build
go build -o api-gateway ./cmd/api-gateway

# Run
./api-gateway
```

## API Documentation

### Base URL

- Development: `http://localhost:8080`
- Production: `https://api.yourcompany.com`

### Authentication

#### Login (Get JWT Token)

**Endpoint:** `POST /auth/login`

**Request:**
```json
{
  "email": "demo@example.com",
  "password": "demo123"
}
```

**Response:** `200 OK`
```json
{
  "token": "eyJhbGciOiJIUzI1NiIs...",
  "expires_at": "2025-12-21T10:00:00Z",
  "user": {
    "id": "demo-user-1",
    "email": "demo@example.com",
    "role": "user",
    "is_active": true
  }
}
```

**Example:**
```bash
curl -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"demo@example.com","password":"demo123"}'
```

#### Generate API Key

**Endpoint:** `POST /api/v1/admin/apikeys`  
**Auth:** Required (JWT)

**Request:**
```json
{
  "user_id": "user-123",
  "description": "Production API key"
}
```

**Response:** `201 Created`
```json
{
  "api_key": "gw_abc123def456...",
  "user_id": "demo-user-1",
  "created_at": "2025-12-20T10:00:00Z"
}
```

### Task Queue API (Proxied)

#### Create Job

**Endpoint:** `POST /api/v1/jobs`  
**Auth:** Required

**Request:**
```json
{
  "job_type": "send_email",
  "payload": {
    "to": "user@example.com",
    "subject": "Welcome"
  },
  "priority": 50
}
```

**Response:** `201 Created`
```json
{
  "id": "job_123",
  "status": "pending",
  "created_at": "2025-12-20T10:00:00Z"
}
```

**Example:**
```bash
# Using JWT
curl -X POST http://localhost:8080/api/v1/jobs \
  -H "Authorization: Bearer <JWT_TOKEN>" \
  -H "Content-Type: application/json" \
  -d '{"job_type":"send_email","payload":{"to":"user@example.com"}}'

# Using API Key
curl -X POST http://localhost:8080/api/v1/jobs \
  -H "X-API-Key: gw_demo_key_12345" \
  -H "Content-Type: application/json" \
  -d '{"job_type":"send_email","payload":{"to":"user@example.com"}}'
```

#### Get Job Status

**Endpoint:** `GET /api/v1/jobs/{id}`  
**Auth:** Required

**Response:** `200 OK`
```json
{
  "id": "job_123",
  "job_type": "send_email",
  "status": "completed",
  "created_at": "2025-12-20T10:00:00Z",
  "completed_at": "2025-12-20T10:00:30Z"
}
```

### Event Engine API (Proxied)

#### Submit Event

**Endpoint:** `POST /api/v1/events`  
**Auth:** Required

**Request:**
```json
{
  "event_type": "transaction.created",
  "payload": {
    "user_id": "user_123",
    "amount": 25000.00
  }
}
```

**Response:** `202 Accepted`
```json
{
  "event_id": "evt_123",
  "event_type": "transaction.created",
  "timestamp": "2025-12-20T10:00:00Z"
}
```

### WebSocket API (Proxied)

#### Connect to WebSocket

**Endpoint:** `ws://localhost:8080/api/v1/ws`  
**Auth:** Required (via query parameter or header)

**Example:**
```javascript
// Using JWT in header
const ws = new WebSocket('ws://localhost:8080/api/v1/ws', {
  headers: {
    'Authorization': 'Bearer ' + jwtToken
  }
});

ws.onopen = () => {
  // Subscribe to topic
  ws.send(JSON.stringify({
    type: 'subscribe',
    topic: 'alerts.high'
  }));
};

ws.onmessage = (event) => {
  const message = JSON.parse(event.data);
  console.log('Received:', message);
};
```

#### Publish Message (HTTP)

**Endpoint:** `POST /api/v1/publish`  
**Auth:** Required

**Request:**
```json
{
  "topic": "alerts.high",
  "data": {
    "message": "High value transaction detected",
    "severity": "high"
  }
}
```

**Response:** `202 Accepted`

### Health & Monitoring

#### Health Check

**Endpoint:** `GET /health`  
**Auth:** Not required

**Response:** `200 OK` or `503 Service Unavailable`
```json
{
  "status": "healthy",
  "version": "1.0.0",
  "timestamp": "2025-12-20T10:00:00Z",
  "services": [
    {
      "name": "task-queue",
      "url": "http://task-queue:8080/health",
      "healthy": true,
      "latency_ms": 5
    },
    {
      "name": "event-engine",
      "url": "http://event-engine:8081/health",
      "healthy": true,
      "latency_ms": 3
    },
    {
      "name": "websocket-server",
      "url": "http://websocket-server:8082/health",
      "healthy": true,
      "latency_ms": 2
    }
  ]
}
```

#### Readiness Check

**Endpoint:** `GET /ready`  
**Auth:** Not required

**Response:** `200 OK`
```json
{
  "status": "ready",
  "version": "1.0.0",
  "timestamp": "2025-12-20T10:00:00Z"
}
```

#### Version

**Endpoint:** `GET /version`  
**Auth:** Not required

**Response:** `200 OK`
```json
{
  "version": "1.0.0",
  "service": "api-gateway",
  "timestamp": "2025-12-20T10:00:00Z"
}
```

## Configuration

All configuration via environment variables. See [.env.example](.env.example).

### Server Settings

| Variable | Default | Description |
|----------|---------|-------------|
| `SERVER_PORT` | `8080` | Main API server port |
| `METRICS_PORT` | `9090` | Prometheus metrics port |
| `READ_TIMEOUT` | `30s` | HTTP read timeout |
| `WRITE_TIMEOUT` | `30s` | HTTP write timeout |
| `IDLE_TIMEOUT` | `120s` | HTTP idle timeout |
| `ENVIRONMENT` | `development` | Environment name |

### Authentication

| Variable | Default | Description |
|----------|---------|-------------|
| `ENABLE_AUTHENTICATION` | `true` | Enable/disable auth |
| `JWT_SECRET` | _(required)_ | JWT signing secret |
| `JWT_EXPIRATION_HOURS` | `24` | Token expiration time |
| `API_KEY_HEADER_NAME` | `X-API-Key` | API key header name |

### Rate Limiting

| Variable | Default | Description |
|----------|---------|-------------|
| `ENABLE_RATE_LIMITING` | `true` | Enable/disable rate limiting |
| `RATE_LIMIT_PER_MINUTE` | `60` | Requests per minute |
| `RATE_LIMIT_BURST` | `10` | Burst allowance |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `REDIS_PASSWORD` | _(empty)_ | Redis password |
| `REDIS_DB` | `0` | Redis database number |

### Service Endpoints

| Variable | Default | Description |
|----------|---------|-------------|
| `TASK_QUEUE_URL` | `http://localhost:8080` | Task Queue service URL |
| `EVENT_ENGINE_URL` | `http://localhost:8081` | Event Engine service URL |
| `WEBSOCKET_URL` | `http://localhost:8082` | WebSocket Server URL |

### Proxy Settings

| Variable | Default | Description |
|----------|---------|-------------|
| `PROXY_TIMEOUT` | `30s` | Proxy request timeout |
| `MAX_IDLE_CONNS` | `100` | Max idle connections |
| `IDLE_CONN_TIMEOUT` | `90s` | Idle connection timeout |
| `ENABLE_CIRCUIT_BREAKER` | `true` | Enable circuit breaker |
| `CIRCUIT_BREAKER_THRESHOLD` | `5` | Failure threshold |
| `CIRCUIT_BREAKER_TIMEOUT` | `60s` | Circuit open duration |

### CORS

| Variable | Default | Description |
|----------|---------|-------------|
| `ENABLE_CORS` | `true` | Enable CORS |
| `CORS_ALLOW_ORIGINS` | `*` | Allowed origins (comma-separated) |
| `CORS_ALLOW_METHODS` | `GET,POST,PUT,DELETE,OPTIONS` | Allowed methods |
| `CORS_ALLOW_HEADERS` | `Content-Type,Authorization,X-API-Key,X-Trace-ID` | Allowed headers |

## Metrics

Exposed at `http://localhost:9090/metrics`

### Request Metrics

- `gateway_requests_total{method,path,status}` - Total requests (Counter)
- `gateway_request_duration_seconds{method,path}` - Request duration (Histogram)

### Proxy Metrics

- `gateway_proxy_requests_total{service,method,status}` - Proxied requests (Counter)
- `gateway_proxy_duration_seconds{service}` - Proxy duration (Histogram)
- `gateway_proxy_errors_total{service,error_type}` - Proxy errors (Counter)

### Authentication Metrics

- `gateway_auth_requests_total{type,status}` - Auth attempts (Counter)
  - Types: `jwt`, `apikey`
  - Status: `success`, `failure`

### Rate Limiting Metrics

- `gateway_rate_limited_requests_total{user_id,ip}` - Rate limited requests (Counter)
- `gateway_rate_limit_remaining{user_id}` - Remaining quota (Gauge)

### Circuit Breaker Metrics

- `gateway_circuit_breaker_state{service}` - Circuit state (Gauge)
  - 0=closed, 1=open, 2=half-open
- `gateway_circuit_breaker_trips_total{service}` - Circuit trips (Counter)

### WebSocket Metrics

- `gateway_active_websockets` - Active WebSocket connections (Gauge)
- `gateway_websocket_messages_total{direction}` - WebSocket messages (Counter)

### Service Health Metrics

- `gateway_service_health{service}` - Service health status (Gauge)
  - 1=healthy, 0=unhealthy

## Security

### Authentication Methods

1. **JWT Tokens** (Recommended for user authentication)
   - Short-lived (24 hours default)
   - Stateless validation
   - User context embedded in token

2. **API Keys** (Recommended for service-to-service)
   - Long-lived credentials
   - Managed via admin API
   - Prefix: `gw_`

### Demo Credentials

**For Development Only:**
- Email: `demo@example.com`
- Password: `demo123`
- API Key: `gw_demo_key_12345`

**⚠️ Change in Production:**
- Generate strong JWT secret
- Remove demo credentials
- Implement proper user database

### Rate Limiting

- **User-based**: 60 requests/minute per authenticated user
- **IP-based**: 60 requests/minute per IP (unauthenticated)
- **Burst**: 10 additional requests allowed
- **Headers**: Response includes `X-RateLimit-Limit` and `X-RateLimit-Remaining`

### Circuit Breaker

- **Threshold**: 5 consecutive failures
- **Open Duration**: 60 seconds
- **Half-Open**: Single test request after timeout
- **Auto-Recovery**: Closes on successful request

## Development

### Project Structure

```
api-gateway/
├── cmd/
│   └── api-gateway/
│       └── main.go              # Application entry point
├── internal/
│   ├── api/
│   │   └── server.go            # API server and routing
│   ├── auth/
│   │   ├── jwt.go               # JWT management
│   │   └── apikey.go            # API key management
│   ├── config/
│   │   └── config.go            # Configuration management
│   ├── domain/
│   │   └── models.go            # Domain models
│   ├── health/
│   │   └── health.go            # Health checking
│   ├── middleware/
│   │   └── middleware.go        # HTTP middleware
│   ├── observability/
│   │   ├── logger.go            # Structured logging
│   │   └── metrics.go           # Prometheus metrics
│   ├── proxy/
│   │   ├── http.go              # HTTP proxying
│   │   └── websocket.go         # WebSocket proxying
│   └── ratelimit/
│       └── ratelimit.go         # Rate limiting
├── .env.example                 # Configuration template
├── .gitignore                   # Git ignore rules
├── docker-compose.yml           # Docker deployment
├── Dockerfile                   # Container build
├── go.mod                       # Go dependencies
└── README.md                    # This file
```

### Local Testing

```bash
# Start Redis
docker run -d -p 6379:6379 redis:7-alpine

# Run API Gateway
go run cmd/api-gateway/main.go

# Test authentication
curl -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"demo@example.com","password":"demo123"}'

# Test proxying (with token from above)
curl http://localhost:8080/api/v1/jobs \
  -H "Authorization: Bearer <TOKEN>"
```

### Integration Testing

```bash
# Test full flow
TOKEN=$(curl -s -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"demo@example.com","password":"demo123"}' \
  | jq -r '.token')

# Create job via gateway
curl -X POST http://localhost:8080/api/v1/jobs \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"job_type":"test","payload":{}}'

# Submit event via gateway
curl -X POST http://localhost:8080/api/v1/events \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"event_type":"test","payload":{}}'
```

## Production Deployment

### Environment Variables

**Required:**
- `JWT_SECRET` - Strong random secret (32+ characters)

**Recommended:**
- `ENABLE_AUTHENTICATION=true`
- `ENABLE_RATE_LIMITING=true`
- `ENABLE_CIRCUIT_BREAKER=true`
- `CORS_ALLOW_ORIGINS` - Specific domains only

### Monitoring

**Grafana Dashboard:**
- Request rate: `rate(gateway_requests_total[5m])`
- Error rate: `rate(gateway_proxy_errors_total[5m])`
- Latency: `gateway_proxy_duration_seconds`
- Circuit breaker state: `gateway_circuit_breaker_state`

**Alerts:**
```yaml
- alert: HighErrorRate
  expr: rate(gateway_proxy_errors_total[5m]) > 10
  annotations:
    summary: "High proxy error rate detected"

- alert: CircuitBreakerOpen
  expr: gateway_circuit_breaker_state > 0
  annotations:
    summary: "Circuit breaker opened for {{ $labels.service }}"
```

## License

Enterprise Real-Time Operations Platform - Proprietary

---

**Phase 4: API Gateway** - Final Phase of Enterprise Real-Time Operations Platform  
**Version**: 1.0.0  
**Status**: Production Ready  
**Complete Platform**: ✅ All 4 Phases Deployed
