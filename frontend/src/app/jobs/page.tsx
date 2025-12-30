'use client';

import React, { useState, useEffect } from 'react';
import { jobs } from '@/lib/api';
import { useAuth } from '@/lib/auth-context';
import { Job } from '@/types/api';

const statusColors = {
  pending: 'text-gray-600 bg-gray-100',
  running: 'text-blue-800 bg-blue-100',
  completed: 'text-green-800 bg-green-100',
  failed: 'text-red-800 bg-red-100',
};

export default function JobsPage() {
  const { isAuthenticated } = useAuth();
  const [jobsData, setJobsData] = useState<Job[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string>('');
  const [filter, setFilter] = useState<string>('all');
  const [selectedJob, setSelectedJob] = useState<Job | null>(null);

  useEffect(() => {
    if (isAuthenticated) {
      loadJobs();
    }
  }, [isAuthenticated]);

  const loadJobs = async () => {
    try {
      setIsLoading(true);
      const response = await jobs.list({ limit: 50 });
      setJobsData(response.jobs || []);
    } catch (err) {
      console.error('Failed to load jobs:', err);
      setError('Failed to load jobs');
    } finally {
      setIsLoading(false);
    }
  };

  const loadJobDetails = async (jobId: string) => {
    try {
      const response = await jobs.get(jobId);
      setSelectedJob(response);
    } catch (err) {
      console.error('Failed to load job details:', err);
    }
  };

  const filteredJobs = jobsData.filter(job => {
    if (filter === 'all') return true;
    return job.status === filter;
  });

  const formatTimestamp = (timestamp: string) => {
    return new Date(timestamp).toLocaleString();
  };

  if (isLoading && jobsData.length === 0) {
    return (
      <div className="flex justify-center items-center h-64">
        <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-blue-600"></div>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex justify-between items-center">
        <h1 className="text-2xl font-bold text-gray-900">Jobs</h1>

        <div className="flex items-center space-x-4">
          <select
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            className="rounded-md border-gray-300 shadow-sm focus:border-blue-500 focus:ring-blue-500"
          >
            <option value="all">All Statuses</option>
            <option value="pending">Pending</option>
            <option value="running">Running</option>
            <option value="completed">Completed</option>
            <option value="failed">Failed</option>
          </select>

          <button
            onClick={loadJobs}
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

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        {/* Jobs List */}
        <div className="bg-white shadow overflow-hidden sm:rounded-md">
          <div className="max-h-96 overflow-y-auto">
            {filteredJobs.length === 0 ? (
              <div className="p-6 text-center text-gray-500">
                No jobs found.
              </div>
            ) : (
              <ul className="divide-y divide-gray-200">
                {filteredJobs.map((job) => (
                  <li
                    key={job.job_id}
                    className="px-6 py-4 cursor-pointer hover:bg-gray-50"
                    onClick={() => loadJobDetails(job.job_id)}
                  >
                    <div className="flex items-center justify-between">
                      <div className="flex-1">
                        <div className="flex items-center space-x-3">
                          <span className={`inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium ${statusColors[job.status]}`}>
                            {job.status.toUpperCase()}
                          </span>
                          <span className="text-sm font-medium text-gray-900">
                            {job.job_type}
                          </span>
                        </div>
                        <div className="mt-1 text-sm text-gray-600">
                          ID: {job.job_id}
                        </div>
                        <div className="mt-1 text-sm text-gray-500">
                          {formatTimestamp(job.created_at)}
                        </div>
                        {job.last_error && (
                          <div className="mt-1 text-sm text-red-600">
                            Error: {job.last_error}
                          </div>
                        )}
                      </div>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>

        {/* Job Details */}
        <div className="bg-white shadow overflow-hidden sm:rounded-md">
          <div className="p-6">
            {selectedJob ? (
              <div className="space-y-4">
                <h3 className="text-lg font-medium text-gray-900">
                  Job Details
                </h3>

                <div className="grid grid-cols-2 gap-4">
                  <div>
                    <dt className="text-sm font-medium text-gray-500">Job ID</dt>
                    <dd className="mt-1 text-sm text-gray-900">{selectedJob.job_id}</dd>
                  </div>
                  <div>
                    <dt className="text-sm font-medium text-gray-500">Type</dt>
                    <dd className="mt-1 text-sm text-gray-900">{selectedJob.job_type}</dd>
                  </div>
                  <div>
                    <dt className="text-sm font-medium text-gray-500">Status</dt>
                    <dd className="mt-1">
                      <span className={`inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium ${statusColors[selectedJob.status]}`}>
                        {selectedJob.status.toUpperCase()}
                      </span>
                    </dd>
                  </div>
                  <div>
                    <dt className="text-sm font-medium text-gray-500">Attempt</dt>
                    <dd className="mt-1 text-sm text-gray-900">{selectedJob.attempt}</dd>
                  </div>
                </div>

                {selectedJob.last_error && (
                  <div>
                    <dt className="text-sm font-medium text-gray-500">Last Error</dt>
                    <dd className="mt-1 text-sm text-red-600">{selectedJob.last_error}</dd>
                  </div>
                )}

                {selectedJob.payload && (
                  <div>
                    <dt className="text-sm font-medium text-gray-500">Payload</dt>
                    <dd className="mt-1">
                      <pre className="text-xs bg-gray-50 p-2 rounded overflow-x-auto">
                        {JSON.stringify(selectedJob.payload, null, 2)}
                      </pre>
                    </dd>
                  </div>
                )}

                {selectedJob.history && selectedJob.history.length > 0 && (
                  <div>
                    <dt className="text-sm font-medium text-gray-500">History</dt>
                    <dd className="mt-1">
                      <div className="space-y-2">
                        {selectedJob.history.map((entry, index) => (
                          <div key={index} className="flex items-center space-x-2 text-sm">
                            <span className={`inline-flex items-center px-2 py-1 rounded text-xs font-medium ${statusColors[entry.status]}`}>
                              {entry.status}
                            </span>
                            <span className="text-gray-500">{formatTimestamp(entry.at)}</span>
                          </div>
                        ))}
                      </div>
                    </dd>
                  </div>
                )}
              </div>
            ) : (
              <div className="text-center text-gray-500">
                Select a job to view details
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}