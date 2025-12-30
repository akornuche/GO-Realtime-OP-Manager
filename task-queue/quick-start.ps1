# Task Queue Service - Quick Start (Windows)

Write-Host "=========================================="
Write-Host "  Task Queue Service - Quick Start"
Write-Host "=========================================="
Write-Host ""

# Check for required tools
$dockerInstalled = Get-Command docker -ErrorAction SilentlyContinue
$dockerComposeInstalled = Get-Command docker-compose -ErrorAction SilentlyContinue

if (-not $dockerInstalled) {
    Write-Host "Error: Docker is required but not installed." -ForegroundColor Red
    exit 1
}

if (-not $dockerComposeInstalled) {
    Write-Host "Error: docker-compose is required but not installed." -ForegroundColor Red
    exit 1
}

Write-Host "✓ Docker and docker-compose found" -ForegroundColor Green
Write-Host ""

# Stop any running instances
Write-Host "Stopping any existing services..."
docker-compose down -v 2>$null
Write-Host ""

# Start services
Write-Host "Starting services (this may take a minute)..."
docker-compose up -d --build

# Wait for services to be healthy
Write-Host ""
Write-Host "Waiting for services to be ready..."
Start-Sleep -Seconds 10

# Check health
Write-Host ""
Write-Host "Checking service health..."
$healthy = $false
for ($i = 1; $i -le 30; $i++) {
    try {
        $response = Invoke-WebRequest -Uri "http://localhost:8080/health" -UseBasicParsing -TimeoutSec 2
        if ($response.Content -like "*healthy*") {
            Write-Host "✓ Service is healthy!" -ForegroundColor Green
            $healthy = $true
            break
        }
    } catch {
        Write-Host "  Waiting for service... ($i/30)"
        Start-Sleep -Seconds 2
    }
}

if (-not $healthy) {
    Write-Host "Warning: Service health check timed out" -ForegroundColor Yellow
}

Write-Host ""
Write-Host "=========================================="
Write-Host "  Services are running!"
Write-Host "=========================================="
Write-Host ""
Write-Host "API Server:      http://localhost:8080"
Write-Host "Metrics:         http://localhost:9090/metrics"
Write-Host "Prometheus UI:   http://localhost:9091"
Write-Host ""
Write-Host "=========================================="
Write-Host "  Quick Test"
Write-Host "=========================================="
Write-Host ""

# Create a test job
Write-Host "Creating a test job..."
$timestamp = [int][double]::Parse((Get-Date -UFormat %s))
$body = @{
    job_type = "send_alert"
    payload = @{
        event_id = "evt_test_123"
        message = "Test alert"
    }
    idempotency_key = "test_job_$timestamp"
} | ConvertTo-Json

try {
    $jobResponse = Invoke-RestMethod -Uri "http://localhost:8080/jobs" -Method Post -Body $body -ContentType "application/json"
    $jobId = $jobResponse.id
    Write-Host "✓ Job created with ID: $jobId" -ForegroundColor Green
    Write-Host ""

    # Wait a moment for processing
    Start-Sleep -Seconds 2

    # Check job status
    Write-Host "Checking job status..."
    $jobStatus = Invoke-RestMethod -Uri "http://localhost:8080/jobs/$jobId"
    $jobStatus | ConvertTo-Json -Depth 10
} catch {
    Write-Host "Error creating/checking job: $_" -ForegroundColor Yellow
}

Write-Host ""
Write-Host ""
Write-Host "=========================================="
Write-Host "  Next Steps"
Write-Host "=========================================="
Write-Host ""
Write-Host "1. View logs:"
Write-Host "   docker-compose logs -f task-queue"
Write-Host ""
Write-Host "2. View metrics:"
Write-Host "   Invoke-WebRequest http://localhost:9090/metrics"
Write-Host ""
Write-Host "3. Create another job:"
Write-Host '   Invoke-RestMethod -Uri "http://localhost:8080/jobs" -Method Post -Body ''{"job_type":"send_alert","payload":{"event_id":"evt_456"}}'' -ContentType "application/json"'
Write-Host ""
Write-Host "4. Stop services:"
Write-Host "   docker-compose down"
Write-Host ""
Write-Host "=========================================="
