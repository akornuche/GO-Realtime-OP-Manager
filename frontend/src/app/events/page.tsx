'use client';

import React, { useState, useEffect, useRef } from 'react';
import wsManager from '@/lib/websocket';

interface Event {
  id: string;
  type: string;
  severity: 'low' | 'medium' | 'high' | 'critical';
  message: string;
  timestamp: string;
  data?: any;
}

const severityColors = {
  low: 'text-gray-600 bg-gray-100',
  medium: 'text-yellow-800 bg-yellow-100',
  high: 'text-orange-800 bg-orange-100',
  critical: 'text-red-800 bg-red-100',
};

export default function EventsPage() {
  const [events, setEvents] = useState<Event[]>([]);
  const [isAutoScroll, setIsAutoScroll] = useState(true);
  const [filter, setFilter] = useState<string>('all');
  const eventsEndRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    // Subscribe to live events
    const handleEvent = (data: any) => {
      const newEvent: Event = {
        id: data.event_id || `event_${Date.now()}`,
        type: data.event_type || 'unknown',
        severity: data.severity || 'low',
        message: data.message || JSON.stringify(data),
        timestamp: data.timestamp || new Date().toISOString(),
        data,
      };

      setEvents(prev => [newEvent, ...prev].slice(0, 100)); // Keep last 100 events
    };

    wsManager.subscribe('events.live', handleEvent);

    return () => {
      wsManager.unsubscribe('events.live');
    };
  }, []);

  useEffect(() => {
    if (isAutoScroll && eventsEndRef.current) {
      eventsEndRef.current.scrollIntoView({ behavior: 'smooth' });
    }
  }, [events, isAutoScroll]);

  const filteredEvents = events.filter(event => {
    if (filter === 'all') return true;
    return event.severity === filter;
  });

  const formatTimestamp = (timestamp: string) => {
    return new Date(timestamp).toLocaleTimeString();
  };

  return (
    <div className="space-y-6">
      <div className="flex justify-between items-center">
        <h1 className="text-2xl font-bold text-gray-900">Live Events</h1>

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

          <label className="flex items-center">
            <input
              type="checkbox"
              checked={isAutoScroll}
              onChange={(e) => setIsAutoScroll(e.target.checked)}
              className="rounded border-gray-300 text-blue-600 shadow-sm focus:border-blue-500 focus:ring-blue-500"
            />
            <span className="ml-2 text-sm text-gray-700">Auto-scroll</span>
          </label>
        </div>
      </div>

      <div className="bg-white shadow overflow-hidden sm:rounded-md">
        <div className="max-h-96 overflow-y-auto">
          {filteredEvents.length === 0 ? (
            <div className="p-6 text-center text-gray-500">
              No events received yet. Waiting for live data...
            </div>
          ) : (
            <ul className="divide-y divide-gray-200">
              {filteredEvents.map((event) => (
                <li key={event.id} className="px-6 py-4">
                  <div className="flex items-center justify-between">
                    <div className="flex-1">
                      <div className="flex items-center space-x-3">
                        <span className={`inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium ${severityColors[event.severity]}`}>
                          {event.severity.toUpperCase()}
                        </span>
                        <span className="text-sm font-medium text-gray-900">
                          {event.type}
                        </span>
                        <span className="text-sm text-gray-500">
                          {formatTimestamp(event.timestamp)}
                        </span>
                      </div>
                      <p className="mt-1 text-sm text-gray-600">
                        {event.message}
                      </p>
                      {event.data && (
                        <details className="mt-2">
                          <summary className="text-xs text-gray-500 cursor-pointer hover:text-gray-700">
                            Show raw data
                          </summary>
                          <pre className="mt-1 text-xs bg-gray-50 p-2 rounded overflow-x-auto">
                            {JSON.stringify(event.data, null, 2)}
                          </pre>
                        </details>
                      )}
                    </div>
                  </div>
                </li>
              ))}
            </ul>
          )}
          <div ref={eventsEndRef} />
        </div>
      </div>
    </div>
  );
}