'use client';

import React, { useState, useEffect } from 'react';
import { alerts } from '@/lib/api';
import { useAuth } from '@/lib/auth-context';
import wsManager from '@/lib/websocket';
import { Alert } from '@/types/api';

const severityColors = {
  low: 'text-gray-600 bg-gray-100',
  medium: 'text-yellow-800 bg-yellow-100',
  high: 'text-orange-800 bg-orange-100',
  critical: 'text-red-800 bg-red-100',
};

export default function AlertsPage() {
  const { isAuthenticated } = useAuth();
  const [alertsData, setAlertsData] = useState<Alert[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string>('');
  const [filter, setFilter] = useState<string>('all');

  useEffect(() => {
    if (isAuthenticated) {
      loadAlerts();

      // Subscribe to live alerts
      const handleAlert = (data: any) => {
        if (!data) return; // Guard against null data
        
        const newAlert: Alert = {
          alert_id: data.event_id || `alert_${Date.now()}`,
          event_id: data.event_id || '',
          severity: data.severity || 'low',
          reason: data.reason || data.message || 'Unknown alert',
          created_at: data.timestamp || new Date().toISOString(),
        };

        setAlertsData(prev => [newAlert, ...prev]);
      };

      wsManager.subscribe('alerts.high', handleAlert);

      return () => {
        wsManager.unsubscribe('alerts.high');
      };
    }
  }, [isAuthenticated]);

  const loadAlerts = async () => {
    try {
      setIsLoading(true);
      const response = await alerts.list({ limit: 50 });
      setAlertsData(response.alerts || []);
    } catch (err) {
      console.error('Failed to load alerts:', err);
      setError('Failed to load alerts');
    } finally {
      setIsLoading(false);
    }
  };

  const filteredAlerts = alertsData.filter(alert => {
    if (filter === 'all') return true;
    return alert.severity === filter;
  });

  const formatTimestamp = (timestamp: string) => {
    return new Date(timestamp).toLocaleString();
  };

  if (isLoading && alertsData.length === 0) {
    return (
      <div className="flex justify-center items-center h-64">
        <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-blue-600"></div>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex justify-between items-center">
        <h1 className="text-2xl font-bold text-gray-900">Alerts</h1>

        <div className="flex items-center space-x-4">
          <select
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            className="rounded-md border-gray-300 shadow-sm focus:border-blue-500 focus:ring-blue-500"
          >
            <option value="all">All Severities</option>
            <option value="low">Low</option>
            <option value="medium">Medium</option>
            <option value="high">High</option>
            <option value="critical">Critical</option>
          </select>

          <button
            onClick={loadAlerts}
            className="px-4 py-2 border border-gray-300 rounded-md shadow-sm text-sm font-medium text-gray-700 bg-white hover:bg-gray-50 focus:outline-none focus:ring-2 focus:ring-offset-2 focus:ring-blue-500"
          >
            Refresh
          </button>
        </div>
      </div>

      {error && (
        <div className="rounded-md bg-red-50 p-4">
          <div className="text-sm text-red-700">{error}</div>
        </div>
      )}

      <div className="bg-white shadow overflow-hidden sm:rounded-md">
        {filteredAlerts.length === 0 ? (
          <div className="p-6 text-center text-gray-500">
            No alerts found.
          </div>
        ) : (
          <ul className="divide-y divide-gray-200">
            {filteredAlerts.map((alert) => (
              <li key={alert.alert_id} className="px-6 py-4">
                <div className="flex items-center justify-between">
                  <div className="flex-1">
                    <div className="flex items-center space-x-3">
                      <span className={`inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium ${severityColors[alert.severity]}`}>
                        {alert.severity.toUpperCase()}
                      </span>
                      <span className="text-sm font-medium text-gray-900">
                        {alert.reason}
                      </span>
                    </div>
                    <div className="mt-1 text-sm text-gray-600">
                      Event ID: {alert.event_id}
                    </div>
                    <div className="mt-1 text-sm text-gray-500">
                      {formatTimestamp(alert.created_at)}
                    </div>
                  </div>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}