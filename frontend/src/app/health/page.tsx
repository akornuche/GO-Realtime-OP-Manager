'use client';

import React, { useState, useEffect } from 'react';
import { system } from '@/lib/api';
import { SystemHealth } from '@/types/api';

export default function HealthPage() {
  const [healthData, setHealthData] = useState<SystemHealth | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string>('');

  useEffect(() => {
    loadHealth();
  }, []);

  const loadHealth = async () => {
    try {
      setIsLoading(true);
      const response = await system.health();
      setHealthData(response);
    } catch (err) {
      console.error('Failed to load health data:', err);
      setError('Failed to load system health');
    } finally {
      setIsLoading(false);
    }
  };

  const getStatusColor = (status: string) => {
    switch (status) {
      case 'healthy':
        return 'text-green-800 bg-green-100';
      case 'degraded':
        return 'text-yellow-800 bg-yellow-100';
      case 'unhealthy':
        return 'text-red-800 bg-red-100';
      default:
        return 'text-gray-800 bg-gray-100';
    }
  };

  if (isLoading && !healthData) {
    return (
      <div className="flex justify-center items-center h-64">
        <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-blue-600"></div>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex justify-between items-center">
        <h1 className="text-2xl font-bold text-gray-900">System Health</h1>

        <button
          onClick={loadHealth}
          className="px-4 py-2 border border-gray-300 rounded-md shadow-sm text-sm font-medium text-gray-700 bg-white hover:bg-gray-50 focus:outline-none focus:ring-2 focus:ring-offset-2 focus:ring-blue-500"
        >
          Refresh
        </button>
      </div>

      {error && (
        <div className="rounded-md bg-red-50 p-4">
          <div className="text-sm text-red-700">{error}</div>
        </div>
      )}

      {healthData && (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-6">
          {/* Overall Status */}
          <div className="bg-white overflow-hidden shadow rounded-lg">
            <div className="p-5">
              <div className="flex items-center">
                <div className="flex-shrink-0">
                  <div className={`w-8 h-8 rounded-full flex items-center justify-center ${getStatusColor(healthData.status)}`}>
                    {healthData.status === 'healthy' && '✓'}
                    {healthData.status === 'degraded' && '⚠'}
                    {healthData.status === 'unhealthy' && '✗'}
                  </div>
                </div>
                <div className="ml-5 w-0 flex-1">
                  <dl>
                    <dt className="text-sm font-medium text-gray-500 truncate">
                      Overall Status
                    </dt>
                    <dd className="text-lg font-medium text-gray-900 capitalize">
                      {healthData.status}
                    </dd>
                  </dl>
                </div>
              </div>
            </div>
          </div>

          {/* Queue Metrics */}
          <div className="bg-white overflow-hidden shadow rounded-lg">
            <div className="p-5">
              <div className="flex items-center">
                <div className="flex-shrink-0">
                  <div className="w-8 h-8 rounded-full bg-blue-100 flex items-center justify-center">
                    <span className="text-blue-600 font-semibold">Q</span>
                  </div>
                </div>
                <div className="ml-5 w-0 flex-1">
                  <dl>
                    <dt className="text-sm font-medium text-gray-500 truncate">
                      Task Queue
                    </dt>
                    <dd className="text-lg font-medium text-gray-900">
                      {healthData.queue.pending_jobs} pending
                    </dd>
                    <dd className="text-sm text-gray-600">
                      {healthData.queue.failed_jobs} failed, {healthData.queue.active_workers} workers
                    </dd>
                  </dl>
                </div>
              </div>
            </div>
          </div>

          {/* Events Metrics */}
          <div className="bg-white overflow-hidden shadow rounded-lg">
            <div className="p-5">
              <div className="flex items-center">
                <div className="flex-shrink-0">
                  <div className="w-8 h-8 rounded-full bg-green-100 flex items-center justify-center">
                    <span className="text-green-600 font-semibold">E</span>
                  </div>
                </div>
                <div className="ml-5 w-0 flex-1">
                  <dl>
                    <dt className="text-sm font-medium text-gray-500 truncate">
                      Event Engine
                    </dt>
                    <dd className="text-lg font-medium text-gray-900">
                      {healthData.events.ingest_rate_per_sec}/sec
                    </dd>
                    <dd className="text-sm text-gray-600">
                      Events ingested
                    </dd>
                  </dl>
                </div>
              </div>
            </div>
          </div>

          {/* Realtime Metrics */}
          <div className="bg-white overflow-hidden shadow rounded-lg">
            <div className="p-5">
              <div className="flex items-center">
                <div className="flex-shrink-0">
                  <div className="w-8 h-8 rounded-full bg-purple-100 flex items-center justify-center">
                    <span className="text-purple-600 font-semibold">R</span>
                  </div>
                </div>
                <div className="ml-5 w-0 flex-1">
                  <dl>
                    <dt className="text-sm font-medium text-gray-500 truncate">
                      WebSocket Server
                    </dt>
                    <dd className="text-lg font-medium text-gray-900">
                      {healthData.realtime.active_connections}
                    </dd>
                    <dd className="text-sm text-gray-600">
                      Active connections
                    </dd>
                  </dl>
                </div>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Detailed Metrics */}
      {healthData && (
        <div className="bg-white shadow overflow-hidden sm:rounded-md">
          <div className="px-4 py-5 sm:p-6">
            <h3 className="text-lg leading-6 font-medium text-gray-900 mb-4">
              Detailed Metrics
            </h3>

            <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
              <div>
                <h4 className="text-sm font-medium text-gray-900 mb-2">Queue Details</h4>
                <dl className="space-y-1">
                  <div className="flex justify-between">
                    <dt className="text-sm text-gray-600">Pending Jobs:</dt>
                    <dd className="text-sm font-medium text-gray-900">{healthData.queue.pending_jobs}</dd>
                  </div>
                  <div className="flex justify-between">
                    <dt className="text-sm text-gray-600">Failed Jobs:</dt>
                    <dd className="text-sm font-medium text-gray-900">{healthData.queue.failed_jobs}</dd>
                  </div>
                  <div className="flex justify-between">
                    <dt className="text-sm text-gray-600">Active Workers:</dt>
                    <dd className="text-sm font-medium text-gray-900">{healthData.queue.active_workers}</dd>
                  </div>
                </dl>
              </div>

              <div>
                <h4 className="text-sm font-medium text-gray-900 mb-2">Event Processing</h4>
                <dl className="space-y-1">
                  <div className="flex justify-between">
                    <dt className="text-sm text-gray-600">Ingest Rate:</dt>
                    <dd className="text-sm font-medium text-gray-900">{healthData.events.ingest_rate_per_sec}/sec</dd>
                  </div>
                </dl>
              </div>

              <div>
                <h4 className="text-sm font-medium text-gray-900 mb-2">Real-time Connections</h4>
                <dl className="space-y-1">
                  <div className="flex justify-between">
                    <dt className="text-sm text-gray-600">Active Connections:</dt>
                    <dd className="text-sm font-medium text-gray-900">{healthData.realtime.active_connections}</dd>
                  </div>
                </dl>
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}