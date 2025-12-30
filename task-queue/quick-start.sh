#!/bin/bash

set -e

echo "=========================================="
echo "  Task Queue Service - Quick Start"
echo "=========================================="
echo ""

# Check for required tools
command -v docker >/dev/null 2>&1 || { echo "Error: docker is required but not installed." >&2; exit 1; }
command -v docker-compose >/dev/null 2>&1 || { echo "Error: docker-compose is required but not installed." >&2; exit 1; }

echo "✓ Docker and docker-compose found"
echo ""

# Stop any running instances
echo "Stopping any existing services..."
docker-compose down -v 2>/dev/null || true
echo ""

# Start services
echo "Starting services (this may take a minute)..."
docker-compose up -d --build

# Wait for services to be healthy
echo ""
echo "Waiting for services to be ready..."
sleep 10

# Check health
echo ""
echo "Checking service health..."
for i in {1..30}; do
    if curl -s http://localhost:8080/health | grep -q "healthy"; then
        echo "✓ Service is healthy!"
        break
    fi
    echo "  Waiting for service... ($i/30)"
    sleep 2
done

echo ""
echo "=========================================="
echo "  Services are running!"
echo "=========================================="
echo ""
echo "API Server:      http://localhost:8080"
echo "Metrics:         http://localhost:9090/metrics"
echo "Prometheus UI:   http://localhost:9091"
echo ""
echo "=========================================="
echo "  Quick Test"
echo "=========================================="
echo ""

# Create a test job
echo "Creating a test job..."
JOB_RESPONSE=$(curl -s -X POST http://localhost:8080/jobs \
  -H "Content-Type: application/json" \
  -d '{
    "job_type": "send_alert",
    "payload": {"event_id": "evt_test_123", "message": "Test alert"},
    "idempotency_key": "test_job_'$(date +%s)'"
  }')

JOB_ID=$(echo $JOB_RESPONSE | grep -o '"id":"[^"]*"' | cut -d'"' -f4)

echo "✓ Job created with ID: $JOB_ID"
echo ""

# Wait a moment for processing
sleep 2

# Check job status
echo "Checking job status..."
curl -s http://localhost:8080/jobs/$JOB_ID | python -m json.tool 2>/dev/null || curl -s http://localhost:8080/jobs/$JOB_ID
echo ""
echo ""

echo "=========================================="
echo "  Next Steps"
echo "=========================================="
echo ""
echo "1. View logs:"
echo "   docker-compose logs -f task-queue"
echo ""
echo "2. View metrics:"
echo "   curl http://localhost:9090/metrics | grep task_queue"
echo ""
echo "3. Create another job:"
echo "   curl -X POST http://localhost:8080/jobs \\"
echo "     -H 'Content-Type: application/json' \\"
echo "     -d '{\"job_type\":\"send_alert\",\"payload\":{\"event_id\":\"evt_456\"}}'"
echo ""
echo "4. Stop services:"
echo "   docker-compose down"
echo ""
echo "=========================================="
