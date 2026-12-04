import { useEffect, useRef, useState } from "react";

import type { MessageSearchHit, MessageSearchPage } from "../lib/types";

type MessageSearchPanelProps = {
  onSearch: (query: string) => Promise<MessageSearchPage>;
  onSelectHit: (hit: MessageSearchHit) => void;
  onClose: () => void;
};

type SearchState = {
  status: "idle" | "searching" | "done" | "error";
  hits: MessageSearchHit[];
  error?: string;
};

const SEARCH_DEBOUNCE_MS = 300;

export function MessageSearchPanel({ onSearch, onSelectHit, onClose }: MessageSearchPanelProps) {
  const [query, setQuery] = useState("");
  const [state, setState] = useState<SearchState>({ status: "idle", hits: [] });
  const requestIdRef = useRef(0);

  useEffect(() => {
    const trimmed = query.trim();
    const requestId = requestIdRef.current + 1;
    requestIdRef.current = requestId;

    if (!trimmed) {
      setState({ status: "idle", hits: [] });
      return;
    }

    setState((current) => ({ status: "searching", hits: current.hits }));
    const timer = window.setTimeout(() => {
      onSearch(trimmed)
        .then((page) => {
          if (requestIdRef.current === requestId) {
            setState({ status: "done", hits: page.hits });
          }
        })
        .catch((error: unknown) => {
          if (requestIdRef.current === requestId) {
            setState({
              status: "error",
              hits: [],
              error: error instanceof Error ? error.message : "搜索失败",
            });
          }
        });
    }, SEARCH_DEBOUNCE_MS);

    return () => window.clearTimeout(timer);
  }, [onSearch, query]);

  return (
    <section aria-label="会话内搜索" className="ms-search-panel">
      <div className="ms-search-panel__bar">
        <input
          aria-label="搜索消息"
          className="ms-search-panel__input"
          onChange={(event) => setQuery(event.target.value)}
          placeholder="搜索当前会话的消息"
          type="search"
          value={query}
        />
        <button aria-label="关闭搜索" className="ms-icon-button" onClick={onClose} title="关闭搜索" type="button">
          ×
        </button>
      </div>

      {state.status === "searching" ? (
        <p className="ms-search-panel__status" role="status">
          正在搜索…
        </p>
      ) : null}

      {state.status === "error" ? (
        <p className="ms-search-panel__status ms-search-panel__status--error" role="alert">
          {state.error}
        </p>
      ) : null}

      {state.status === "done" && state.hits.length === 0 ? (
        <p className="ms-search-panel__status" role="status">
          未找到匹配消息
        </p>
      ) : null}

      {state.hits.length > 0 ? (
        <ul aria-label="搜索结果" className="ms-search-results">
          {state.hits.map((hit) => (
            <li key={hit.message.messageId}>
              <button
                className="ms-search-hit"
                onClick={() => onSelectHit(hit)}
                type="button"
              >
                <span className="ms-search-hit__body">{hit.message.body}</span>
                <span className="ms-search-hit__meta">
                  {hit.message.direction === "outgoing" ? "我发出" : "收到"} ·{" "}
                  {formatHitTime(hit.message.createdAt)}
                </span>
              </button>
            </li>
          ))}
        </ul>
      ) : null}
    </section>
  );
}

function formatHitTime(value: string): string {
  const timestamp = Date.parse(value);
  if (!Number.isFinite(timestamp)) {
    return value;
  }
  return new Intl.DateTimeFormat("zh-CN", {
    hour: "2-digit",
    minute: "2-digit",
    month: "numeric",
    day: "numeric",
  }).format(new Date(timestamp));
}
