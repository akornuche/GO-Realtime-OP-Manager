// API Response Types
export interface Job {
  job_id: string;
  job_type: string;
  status: 'pending' | 'running' | 'completed' | 'failed';
  attempt: number;
  last_error?: string;
  created_at: string;
  payload?: Record<string, any>;
  history?: JobHistory[];
}

export interface JobHistory {
  status: 'pending' | 'running' | 'completed' | 'failed';
  at: string;
}

export interface Alert {
  alert_id: string;
  event_id: string;
  severity: 'low' | 'medium' | 'high' | 'critical';
  reason: string;
  created_at: string;
}

export interface SystemHealth {
  queue: {
    pending_jobs: number;
    failed_jobs: number;
    active_workers: number;
  };
  events: {
    ingest_rate_per_sec: number;
  };
  realtime: {
    active_connections: number;
  };
  status: 'healthy' | 'degraded' | 'unhealthy';
}

// API Request Types
export interface LoginRequest {
  email: string;
  password: string;
}

export interface LoginResponse {
  token: string;
  expires_at: string;
  user: User;
}

export interface User {
  ID: string;
  Email: string;
  Role: string;
  IsActive: boolean;
}

// WebSocket Types
export interface WebSocketMessage {
  type: 'subscribe' | 'unsubscribe' | 'ping';
  topic?: string;
  data?: Record<string, any>;
  trace_id?: string;
}

export interface WebSocketData {
  topic: string;
  data: any;
  timestamp?: string;
}

// Component Props Types
export interface BasePageProps {
  className?: string;
}

export interface ConnectionStatus {
  state: 'connected' | 'connecting' | 'disconnected' | 'reconnecting';
  lastConnected?: Date;
}