-- Jobs table with optimized indexes for high-throughput operations
CREATE TABLE IF NOT EXISTS jobs (
    id VARCHAR(64) PRIMARY KEY,
    job_type VARCHAR(100) NOT NULL,
    payload JSONB NOT NULL,
    idempotency_key VARCHAR(255) UNIQUE,
    status VARCHAR(20) NOT NULL,
    priority INTEGER NOT NULL DEFAULT 0,
    attempts INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL DEFAULT 3,
    last_error TEXT,
    trace_id VARCHAR(64),
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    scheduled_for TIMESTAMP WITH TIME ZONE NOT NULL,
    claimed_at TIMESTAMP WITH TIME ZONE,
    claimed_by VARCHAR(100),
    completed_at TIMESTAMP WITH TIME ZONE,
    metadata JSONB,
    
    -- Constraints
    CHECK (priority >= 0),
    CHECK (attempts >= 0),
    CHECK (max_attempts > 0),
    CHECK (status IN ('pending', 'claimed', 'running', 'completed', 'failed', 'retrying'))
);

-- Critical index for FetchNext operation - optimized for job claiming
-- This index supports: WHERE status, scheduled_for <= NOW(), ORDER BY priority, scheduled_for
CREATE INDEX idx_jobs_fetch_next ON jobs (status, scheduled_for, priority DESC, created_at)
    WHERE status IN ('pending', 'retrying');

-- Index for idempotency key lookups
CREATE INDEX idx_jobs_idempotency_key ON jobs (idempotency_key)
    WHERE idempotency_key IS NOT NULL;

-- Index for trace ID correlation
CREATE INDEX idx_jobs_trace_id ON jobs (trace_id)
    WHERE trace_id IS NOT NULL;

-- Index for worker cleanup (releasing claimed jobs)
CREATE INDEX idx_jobs_claimed_by ON jobs (claimed_by, status)
    WHERE claimed_by IS NOT NULL;

-- Index for job type analytics
CREATE INDEX idx_jobs_type_status ON jobs (job_type, status, created_at);

-- Partial index for active jobs monitoring
CREATE INDEX idx_jobs_active ON jobs (status, created_at)
    WHERE status IN ('pending', 'claimed', 'running', 'retrying');
