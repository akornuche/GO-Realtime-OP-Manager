# Distributed Task Queue - Phase 1

## Overview

An enterprise-grade, production-quality distributed task queue system built in Go. This service provides reliable, at-least-once delivery semantics with automatic retries, idempotency support, and graceful failure handling.

## Architecture

### System Design

```
┌─────────────────────────────────────────────────────────────┐
│                      Task Queue Service                      │
├─────────────────────────────────────────────────────────────┤
│                                                               │
│  ┌──────────────┐      ┌──────────────┐     ┌────────────┐  │
│  │  HTTP API    │─────▶│  Job Store   │◀────│ Dispatcher │  │
│  │  (Port 8080) │      │ (PostgreSQL) │     │  + Workers │  │
│  └──────────────┘      └──────────────┘     └────────────┘  │
│         │                                           │         │
│         │                                           │         │
│         ▼                                           ▼         │
│  ┌──────────────────────────────────────────────────────┐   │
│  │            Observability Layer                        │   │
│  │  • Structured Logging (Zap)                          │   │
│  │  • Prometheus Metrics (Port 9090)                    │   │
│  │  • Health Checks                                     │   │
│  │  • Request/Trace ID Propagation                      │   │
│  └──────────────────────────────────────────────────────┘   │
│                                                               │
└─────────────────────────────────────────────────────────────┘
```

### Core Components

#### 1. Job Store (PostgreSQL)
- **Atomic Job Claiming**: Uses `SELECT FOR UPDATE SKIP LOCKED` to prevent duplicate job processing
- **Idempotency**: Duplicate idempotency keys return existing jobs
- **Retry Logic**: Exponential backoff with configurable maximum attempts
- **Optimized Indexes**: Carefully designed indexes for high-throughput operations

#### 2. Worker Dispatcher
- **Bounded Concurrency**: Fixed worker pool size (configurable)
- **Bounded Channels**: Explicit backpressure mechanism
- **Graceful Shutdown**: Drains queue, waits for inflight jobs, releases claimed jobs
- **No Goroutine Leaks**: All goroutines tracked via WaitGroups

#### 3. HTTP API
- **Job Submission**: `POST /jobs` with idempotency support
- **Job Status**: `GET /jobs/{id}`
- **Health Check**: `GET /health`
- **Middleware Stack**:
  - Request ID generation/propagation
  - Structured logging
  - Panic recovery
  - Trace ID propagation

#### 4. Worker Registry
- **Pluggable Workers**: Interface-based worker implementation
- **Dynamic Dispatch**: Routes jobs to appropriate workers based on job type
- **Example Worker**: Demonstrates idempotent job execution

## Key Features

### Reliability Guarantees

✅ **At-Least-Once Delivery**
- Jobs are persisted before acknowledgment
- Worker crashes trigger automatic job requeue
- Atomic status transitions prevent duplicate processing

✅ **Idempotency**
- Duplicate submissions with same idempotency key return existing job
- Workers should implement idempotent operations
- Retry-safe by design

✅ **Crash Safety**
- All state persisted in PostgreSQL
- Claimed jobs released on worker shutdown
- No in-memory state loss

✅ **Graceful Shutdown**
- HTTP server stops accepting new requests
- Job fetcher stops claiming new jobs
- Workers complete current jobs
- Inflight jobs tracked and awaited
- Timeout-based forced shutdown

### Concurrency Control

✅ **No Unbounded Goroutines**
- Fixed worker pool size
- All goroutines tracked with WaitGroups

✅ **Bounded Channels**
- Job queue has explicit capacity
- Backpressure prevents memory exhaustion

✅ **No Hot Path Locks**
- Lock-free job fetching (database-level locking)
- Concurrent job processing

### Observability

✅ **Structured Logging**
- Zap logger with JSON output
- Request/Trace ID correlation
- All operations logged

✅ **Prometheus Metrics**
- Job creation, completion, failure counters
- Job duration histograms
- Queue depth and worker utilization gauges
- Store operation metrics
- HTTP request metrics

✅ **Health Endpoints**
- Database connectivity check
- Service readiness indicator

## API Contract

### Submit Job

**Endpoint**: `POST /jobs`

**Request**:
```json
{
  "job_type": "send_alert",
  "payload": {
    "event_id": "evt_123"
  },
  "idempotency_key": "alert_evt_123",
  "priority": 10,
  "delay_seconds": 0,
  "max_attempts": 3,
  "metadata": {
    "source": "api"
  }
}
```

**Response** (201 Created):
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "job_type": "send_alert",
  "payload": {
    "event_id": "evt_123"
  },
  "idempotency_key": "alert_evt_123",
  "status": "pending",
  "priority": 10,
  "attempts": 0,
  "max_attempts": 3,
  "trace_id": "trace-123",
  "created_at": "2025-12-19T10:00:00Z",
  "updated_at": "2025-12-19T10:00:00Z",
  "scheduled_for": "2025-12-19T10:00:00Z",
  "metadata": {
    "source": "api"
  }
}
```

**Idempotency**: Duplicate `idempotency_key` returns the existing job with same response.

### Get Job Status

**Endpoint**: `GET /jobs/{id}`

**Response** (200 OK):
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "job_type": "send_alert",
  "status": "completed",
  "attempts": 1,
  "max_attempts": 3,
  "created_at": "2025-12-19T10:00:00Z",
  "completed_at": "2025-12-19T10:00:05Z",
  ...
}
```

**Status Values**:
- `pending`: Waiting to be processed
- `claimed`: Claimed by a worker
- `running`: Currently executing
- `completed`: Successfully finished
- `failed`: Permanently failed after max attempts
- `retrying`: Failed but will retry

### Health Check

**Endpoint**: `GET /health`

**Response** (200 OK):
```json
{
  "status": "healthy"
}
```

**Response** (503 Service Unavailable):
```json
{
  "status": "unhealthy",
  "error": "database connection failed"
}
```

## Deployment

### Prerequisites

- Docker and Docker Compose
- PostgreSQL 15+ (or use Docker Compose)
- Go 1.21+ (for local development)

### Quick Start with Docker Compose

1. **Clone and navigate to the project**:
   ```bash
   cd task-queue
   ```

2. **Start all services**:
   ```bash
   docker-compose up --build
   ```

   This starts:
   - PostgreSQL (port 5432)
   - Task Queue Service (ports 8080, 9090)
   - Prometheus (port 9091)

3. **Verify service is running**:
   ```bash
   curl http://localhost:8080/health
   ```

4. **Submit a test job**:
   ```bash
   curl -X POST http://localhost:8080/jobs \
     -H "Content-Type: application/json" \
     -d '{
       "job_type": "send_alert",
       "payload": {"event_id": "evt_123"},
       "idempotency_key": "test_job_1"
     }'
   ```

5. **Check job status**:
   ```bash
   curl http://localhost:8080/jobs/{job_id}
   ```

6. **View metrics**:
   ```bash
   curl http://localhost:9090/metrics
   ```

### Local Development

1. **Install dependencies**:
   ```bash
   go mod download
   ```

2. **Start PostgreSQL**:
   ```bash
   docker-compose up postgres
   ```

3. **Run migrations**:
   ```bash
   psql -h localhost -U taskqueue -d taskqueue -f internal/store/postgres/migrations/001_create_jobs_table.sql
   ```

4. **Set environment variables**:
   ```bash
   cp .env.example .env
   # Edit .env with your configuration
   ```

5. **Run the service**:
   ```bash
   go run cmd/task-queue/main.go
   ```

### Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `DATABASE_URL` | PostgreSQL connection string | **Required** |
| `HTTP_PORT` | HTTP API port | `8080` |
| `METRICS_PORT` | Prometheus metrics port | `9090` |
| `WORKER_COUNT` | Number of concurrent workers | `10` |
| `POLL_INTERVAL` | Job polling interval | `1s` |
| `JOB_TIMEOUT` | Maximum job execution time | `5m` |
| `SHUTDOWN_TIMEOUT` | Graceful shutdown timeout | `30s` |
| `ENVIRONMENT` | Environment name (development/production) | `development` |

## Testing

### Run Unit Tests

```bash
go test ./internal/domain -v
go test ./internal/worker -v
```

### Run Integration Tests

**Note**: Requires PostgreSQL running on localhost:5432

```bash
# Setup test database
createdb taskqueue_test
psql -h localhost -U taskqueue -d taskqueue_test -f internal/store/postgres/migrations/001_create_jobs_table.sql

# Run tests
go test ./internal/store/postgres -v
```

### Run All Tests

```bash
go test ./... -v
```

### Skip Integration Tests

```bash
go test ./... -short -v
```

## Monitoring

### Prometheus Metrics

Access metrics at `http://localhost:9090/metrics`

**Key Metrics**:

- `task_queue_jobs_created_total`: Total jobs created
- `task_queue_jobs_completed_total`: Total jobs completed
- `task_queue_jobs_failed_total`: Total jobs failed
- `task_queue_job_duration_seconds`: Job execution duration
- `task_queue_jobs_in_flight`: Current jobs executing
- `task_queue_job_queue_depth`: Jobs waiting in queue
- `task_queue_worker_utilization`: Worker pool utilization (0-1)

### Structured Logs

Logs are output in JSON format (production) or human-readable (development).

**Example Log**:
```json
{
  "level": "info",
  "ts": 1703001234.567,
  "caller": "worker/dispatcher.go:123",
  "msg": "job completed successfully",
  "service": "task-queue",
  "job_id": "550e8400-e29b-41d4-a716-446655440000",
  "job_type": "send_alert",
  "request_id": "req-123",
  "trace_id": "trace-456",
  "duration": 0.234
}
```

## Failure Scenarios & Handling

### Worker Crash During Job Execution

1. Job status remains `claimed` or `running`
2. On restart, `ReleaseClaimed()` resets jobs to `pending`
3. Jobs are automatically reprocessed

### Database Connection Lost

1. Health check fails immediately
2. HTTP API returns 503
3. Job fetcher logs errors and retries
4. Service continues when connection restored

### Job Execution Failure

1. Error logged with full context
2. `RecordFailure()` increments attempt counter
3. Exponential backoff calculated (2^attempts seconds)
4. Job scheduled for retry if attempts < max_attempts
5. Job marked `failed` after max attempts exceeded

### Graceful Shutdown (SIGTERM/SIGINT)

1. HTTP server stops accepting new connections
2. Job fetcher stops claiming new jobs
3. Workers finish current jobs (up to shutdown timeout)
4. Inflight jobs awaited
5. Remaining claimed jobs released back to queue
6. Service exits cleanly

## Production Considerations

### Database

- **Connection Pooling**: Configured for high throughput (50 max connections)
- **Indexes**: Optimized for `FetchNext` query performance
- **Vacuuming**: Regular VACUUM recommended for job table
- **Partitioning**: Consider partitioning by `created_at` for large scale

### Performance

- **Worker Count**: Tune based on job I/O vs CPU characteristics
- **Poll Interval**: Balance latency vs database load
- **Job Timeout**: Set based on expected job duration
- **Queue Depth**: Monitor `task_queue_job_queue_depth` metric

### Scaling

**Vertical Scaling**:
- Increase worker count
- Larger database instance

**Horizontal Scaling**:
- Run multiple service instances
- Each instance claims jobs independently
- Database lock prevents duplicate claims
- Load balancer not needed (workers pull jobs)

### Security

- Use PostgreSQL SSL in production (`sslmode=require`)
- Rotate database credentials regularly
- Restrict network access to database
- Use secrets management (e.g., Vault, AWS Secrets Manager)

## Implementation Quality Checklist

✅ **Interfaces Before Implementation**
- `JobStore`, `Worker`, `Registry` defined first
- Clear contracts and documentation

✅ **No Magic Behavior**
- Explicit configuration
- Predictable defaults
- No hidden assumptions

✅ **Crash-Safe Persistence**
- All state in PostgreSQL
- No critical in-memory state

✅ **Graceful Shutdown**
- Signal handling
- Context-based cancellation
- Resource cleanup

✅ **Bounded Concurrency**
- Fixed worker pool
- Bounded job queue
- WaitGroup tracking

✅ **Observability**
- Structured logging throughout
- Comprehensive metrics
- Health endpoints

✅ **Tests for Critical Paths**
- Domain logic tested
- Worker registry tested
- Integration tests for store

## Next Steps (Phase 2)

The foundation is now complete. Phase 2 will build the Real-Time Event Processing Engine that depends on this task queue for job creation.

**Phase 2 Scope**:
- Event ingestion API
- Rule engine implementation
- Event validation and enrichment
- Integration with Task Queue via HTTP
- Pipeline architecture with bounded channels

## License

Enterprise Internal Use Only

## Support

For issues or questions, contact the infrastructure team.
