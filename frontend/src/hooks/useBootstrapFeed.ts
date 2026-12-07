import { startTransition, useCallback, useEffect, useRef, useState } from "react";

import type { LocalApi } from "../lib/api";
import { applyAgentEvent } from "../lib/snapshot-store";
import type { BootstrapSnapshot } from "../lib/types";

const SNAPSHOT_REFRESH_INTERVAL_MS = 3000;

export const BOOTSTRAP_TIMEOUT_MS = 8000;

function withTimeout<T>(promise: Promise<T>, timeoutMs: number): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const timer = window.setTimeout(() => {
      reject(new Error("连接本机 shareme 服务超时"));
    }, timeoutMs);
    promise.then(
      (value) => {
        window.clearTimeout(timer);
        resolve(value);
      },
      (error) => {
        window.clearTimeout(timer);
        reject(error);
      },
    );
  });
}

export type BootstrapFeedState = {
  snapshot: BootstrapSnapshot | null;
  errorMessage?: string;
  updateSnapshot: (updater: (current: BootstrapSnapshot) => BootstrapSnapshot) => void;
};

export function useBootstrapFeed(api: LocalApi): BootstrapFeedState {
  const [snapshot, setSnapshot] = useState<BootstrapSnapshot | null>(null);
  const [errorMessage, setErrorMessage] = useState<string>();
  const uiReadyReportedRef = useRef(false);

  const updateSnapshot = useCallback(
    (updater: (current: BootstrapSnapshot) => BootstrapSnapshot) => {
      startTransition(() => {
        setSnapshot((current) => (current ? updater(current) : current));
      });
    },
    [],
  );

  useEffect(() => {
    let subscription: ReturnType<LocalApi["subscribeEvents"]> | undefined;
    let disposed = false;
    let loading = false;

    const load = async (subscribeAfterLoad: boolean) => {
      if (loading) {
        return;
      }
      loading = true;
      try {
        const next = await withTimeout(api.bootstrap(), BOOTSTRAP_TIMEOUT_MS);
        if (disposed) {
          return;
        }
        setErrorMessage(undefined);
        setSnapshot((current) => reconcileBootstrapSnapshot(current, next));
        if (!subscription) {
          subscription = api.subscribeEvents({
            lastEventSeq: next.eventSeq ?? 0,
            onEvent: (event) => {
              startTransition(() => {
                setSnapshot((current) => applyAgentEvent(current, event));
              });
            },
          });
        }
      } catch (error) {
        if (disposed || !subscribeAfterLoad) {
          return;
        }
        setErrorMessage(error instanceof Error ? error.message : "unknown error");
      } finally {
        loading = false;
      }
    };

    void load(true);
    const timer = window.setInterval(() => {
      void load(false);
    }, SNAPSHOT_REFRESH_INTERVAL_MS);

    return () => {
      disposed = true;
      window.clearInterval(timer);
      subscription?.close();
    };
  }, [api]);

  useEffect(() => {
    const notifyUiReady = api.notifyUiReady;
    if (!notifyUiReady || !snapshot || errorMessage || uiReadyReportedRef.current) {
      return;
    }
    uiReadyReportedRef.current = true;
    void notifyUiReady().catch(() => {
      uiReadyReportedRef.current = false;
    });
  }, [api, errorMessage, snapshot]);

  return { snapshot, errorMessage, updateSnapshot };
}

function reconcileBootstrapSnapshot(
  current: BootstrapSnapshot | null,
  next: BootstrapSnapshot,
): BootstrapSnapshot {
  if (current && (next.eventSeq ?? 0) < (current.eventSeq ?? 0)) {
    return current;
  }
  return next;
}
