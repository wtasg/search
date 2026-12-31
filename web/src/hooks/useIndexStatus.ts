import { useCallback, useEffect, useRef, useState } from "react";
import type { SearchApiClient } from "../api";
import type { IndexStatus, StatusResponse } from "../types/api";

const POLL_INTERVAL_MS = 500;

export interface UseIndexStatusState {
  status: StatusResponse | null;
  statusError: string | null;
  indexStatus: IndexStatus | null;
  indexError: string | null;
  starting: boolean;
  refreshStatus: () => Promise<void>;
  startIndexing: (path: string) => Promise<void>;
}

export function useIndexStatus(client: SearchApiClient): UseIndexStatusState {
  const [status, setStatus] = useState<StatusResponse | null>(null);
  const [statusError, setStatusError] = useState<string | null>(null);
  const [indexStatus, setIndexStatus] = useState<IndexStatus | null>(null);
  const [indexError, setIndexError] = useState<string | null>(null);
  const [starting, setStarting] = useState(false);
  const pollRef = useRef<number | null>(null);

  const stopPolling = useCallback(() => {
    if (pollRef.current !== null) {
      window.clearInterval(pollRef.current);
      pollRef.current = null;
    }
  }, []);

  const refreshStatus = useCallback(async () => {
    try {
      const data = await client.getStatus();
      setStatus(data);
      setStatusError(null);
    } catch (err) {
      setStatusError(err instanceof Error ? err.message : "Failed to load index status");
    }
  }, [client]);

  const startPolling = useCallback(() => {
    stopPolling();
    pollRef.current = window.setInterval(async () => {
      try {
        const next = await client.getIndexStatus();
        setIndexStatus(next);
        if (!next.indexing) {
          stopPolling();
          await refreshStatus();
        }
      } catch (err) {
        setIndexError(err instanceof Error ? err.message : "Failed to check indexing progress");
        stopPolling();
      }
    }, POLL_INTERVAL_MS);
  }, [client, refreshStatus, stopPolling]);

  // Initial load and reconnect to any active indexing job.
  useEffect(() => {
    let active = true;
    void refreshStatus();
    void client
      .getIndexStatus()
      .then((initial) => {
        if (!active) return;
        setIndexStatus(initial);
        if (initial.indexing) {
          startPolling();
        }
      })
      .catch(() => {
        // Ignore initial poll failure; statusError covers server reachability.
      });

    return () => {
      active = false;
      stopPolling();
    };
  }, [client, refreshStatus, startPolling, stopPolling]);

  const startIndexing = useCallback(
    async (path: string) => {
      const trimmed = path.trim();
      if (!trimmed) {
        setIndexError("Enter a directory path to index.");
        return;
      }
      setStarting(true);
      setIndexError(null);
      try {
        await client.startIndex(trimmed);
        setIndexStatus({
          indexing: true,
          indexPath: trimmed,
          current: 0,
          total: 0,
          currentFile: "",
        });
        startPolling();
      } catch (err) {
        setIndexError(err instanceof Error ? err.message : "Failed to start indexing");
      } finally {
        setStarting(false);
      }
    },
    [client, startPolling],
  );

  return {
    status,
    statusError,
    indexStatus,
    indexError,
    starting,
    refreshStatus,
    startIndexing,
  };
}
