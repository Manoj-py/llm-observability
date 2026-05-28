"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import {
  cancelConversation,
  createConversation,
  getConversation,
  listConversations,
  listProviders,
  streamMessage,
} from "@/lib/api";
import type { Conversation, Message, ProviderInfo, Usage } from "@/lib/types";

function StatusBadge({ status }: { status: Conversation["status"] }) {
  const styles: Record<string, string> = {
    active: "bg-emerald-900/60 text-emerald-300",
    cancelled: "bg-amber-900/60 text-amber-300",
    archived: "bg-neutral-800 text-neutral-400",
  };
  return (
    <span className={`rounded px-1.5 py-0.5 text-[10px] uppercase tracking-wide ${styles[status] ?? ""}`}>
      {status}
    </span>
  );
}

export default function Page() {
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [messages, setMessages] = useState<Message[]>([]);
  const [input, setInput] = useState("");
  const [streaming, setStreaming] = useState(false);
  const [streamingId, setStreamingId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [lastUsage, setLastUsage] = useState<Usage | null>(null);
  const [providers, setProviders] = useState<ProviderInfo[]>([]);
  const [selectedProvider, setSelectedProvider] = useState<string>("");
  const endRef = useRef<HTMLDivElement>(null);
  const abortRef = useRef<AbortController | null>(null);

  const active = conversations.find((c) => c.id === activeId) ?? null;

  const refreshConversations = useCallback(async () => {
    try {
      setConversations(await listConversations());
    } catch (e) {
      setError((e as Error).message);
    }
  }, []);

  useEffect(() => {
    refreshConversations();
  }, [refreshConversations]);

  useEffect(() => {
    listProviders()
      .then((p) => {
        setProviders(p);
        const def = p.find((x) => x.default) ?? p[0];
        if (def) setSelectedProvider(def.name);
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages]);

  async function newChat() {
    setError(null);
    try {
      const conv = await createConversation({ provider: selectedProvider });
      await refreshConversations();
      setActiveId(conv.id);
      setMessages([]);
      setLastUsage(null);
    } catch (e) {
      setError((e as Error).message);
    }
  }

  async function openConversation(id: string) {
    if (streaming) return;
    setError(null);
    try {
      const { messages } = await getConversation(id);
      setActiveId(id);
      setMessages(messages);
      setLastUsage(null);
    } catch (e) {
      setError((e as Error).message);
    }
  }

  async function handleSend(e: React.FormEvent) {
    e.preventDefault();
    const content = input.trim();
    if (!content || streaming) return;

    setError(null);
    let convId = activeId;
    if (!convId) {
      try {
        const conv = await createConversation({ provider: selectedProvider });
        convId = conv.id;
        setActiveId(conv.id);
      } catch (e) {
        setError((e as Error).message);
        return;
      }
    }

    const userMsg: Message = {
      id: crypto.randomUUID(),
      conversation_id: convId,
      role: "user",
      content,
      seq: 0,
      token_count: 0,
      created_at: new Date().toISOString(),
    };
    const asstId = crypto.randomUUID();
    const asstMsg: Message = { ...userMsg, id: asstId, role: "assistant", content: "" };

    setMessages((m) => [...m, userMsg, asstMsg]);
    setInput("");
    setLastUsage(null);
    setStreaming(true);
    setStreamingId(asstId);

    const controller = new AbortController();
    abortRef.current = controller;

    await streamMessage(convId, content, {
      signal: controller.signal,
      onDelta: (delta) =>
        setMessages((m) =>
          m.map((x) => (x.id === asstId ? { ...x, content: x.content + delta } : x)),
        ),
      onDone: (data) => {
        setMessages((m) => m.map((x) => (x.id === asstId ? data.message : x)));
        setLastUsage(data.usage);
      },
      onError: (msg) => setError(msg),
    });

    abortRef.current = null;
    setStreaming(false);
    setStreamingId(null);
    await refreshConversations();
  }

  function handleStop() {
    abortRef.current?.abort();
  }

  async function handleCancelConversation() {
    if (!activeId) return;
    try {
      await cancelConversation(activeId);
      await refreshConversations();
    } catch (e) {
      setError((e as Error).message);
    }
  }

  const isCancelled = active?.status === "cancelled";

  return (
    <div className="flex h-screen">
      {/* Sidebar */}
      <aside className="flex w-72 shrink-0 flex-col border-r border-neutral-800">
        <div className="space-y-2 border-b border-neutral-800 p-3">
          <button
            onClick={newChat}
            className="w-full rounded-md bg-indigo-600 py-2 text-sm font-medium hover:bg-indigo-500"
          >
            + New chat
          </button>
          {providers.length > 1 && (
            <select
              value={selectedProvider}
              onChange={(e) => setSelectedProvider(e.target.value)}
              title="Provider for the next new chat"
              className="w-full rounded-md border border-neutral-700 bg-neutral-900 px-2 py-1.5 text-xs text-neutral-300"
            >
              {providers.map((p) => (
                <option key={p.name} value={p.name}>
                  {p.name} · {p.model}
                </option>
              ))}
            </select>
          )}
        </div>
        <div className="flex-1 overflow-y-auto">
          {conversations.length === 0 && (
            <p className="p-4 text-sm text-neutral-500">No conversations yet.</p>
          )}
          {conversations.map((c) => (
            <button
              key={c.id}
              onClick={() => openConversation(c.id)}
              className={`block w-full border-b border-neutral-900 px-3 py-2 text-left hover:bg-neutral-900 ${
                c.id === activeId ? "bg-neutral-900" : ""
              }`}
            >
              <div className="truncate text-sm">{c.title}</div>
              <div className="mt-1 flex items-center gap-2 text-xs text-neutral-500">
                <span className="truncate">{c.model}</span>
                <StatusBadge status={c.status} />
              </div>
            </button>
          ))}
        </div>
      </aside>

      {/* Main */}
      <main className="flex flex-1 flex-col">
        <header className="flex items-center justify-between border-b border-neutral-800 p-3">
          <div className="min-w-0">
            <div className="truncate text-sm font-medium">
              {active ? active.title : "LLM Observability Chat"}
            </div>
            <div className="text-xs text-neutral-500">
              {active ? `${active.provider} · ${active.model}` : "Start a new conversation"}
            </div>
          </div>
          {active && active.status === "active" && (
            <button
              onClick={handleCancelConversation}
              className="rounded border border-neutral-700 px-2 py-1 text-xs text-neutral-300 hover:bg-neutral-800"
            >
              Cancel conversation
            </button>
          )}
        </header>

        <div className="flex-1 overflow-y-auto p-4">
          <div className="mx-auto flex max-w-2xl flex-col gap-4">
            {messages.length === 0 && (
              <p className="mt-20 text-center text-sm text-neutral-600">Ask anything to begin.</p>
            )}
            {messages.map((m) => {
              const isStreamingMsg = m.id === streamingId;
              return (
                <div key={m.id} className={`flex ${m.role === "user" ? "justify-end" : "justify-start"}`}>
                  <div
                    className={`max-w-[80%] whitespace-pre-wrap rounded-2xl px-4 py-2 text-sm ${
                      m.role === "user" ? "bg-indigo-600 text-white" : "bg-neutral-800 text-neutral-100"
                    }`}
                  >
                    {m.content === "" && isStreamingMsg ? (
                      <span className="text-neutral-400">thinking…</span>
                    ) : (
                      <>
                        {m.content}
                        {isStreamingMsg && <span className="ml-0.5 animate-pulse">▌</span>}
                      </>
                    )}
                  </div>
                </div>
              );
            })}
            <div ref={endRef} />
          </div>
        </div>

        {error && (
          <div className="border-t border-red-900 bg-red-950/60 px-4 py-2 text-sm text-red-300">
            {error}
          </div>
        )}

        <form onSubmit={handleSend} className="border-t border-neutral-800 p-3">
          <div className="mx-auto flex max-w-2xl gap-2">
            <input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              placeholder={isCancelled ? "This conversation is cancelled" : "Type a message…"}
              disabled={streaming || isCancelled}
              className="flex-1 rounded-md border border-neutral-700 bg-neutral-900 px-3 py-2 text-sm outline-none focus:border-indigo-500 disabled:opacity-50"
            />
            {streaming ? (
              <button
                type="button"
                onClick={handleStop}
                className="rounded-md bg-red-600 px-4 py-2 text-sm font-medium hover:bg-red-500"
              >
                Stop
              </button>
            ) : (
              <button
                type="submit"
                disabled={isCancelled || !input.trim()}
                className="rounded-md bg-indigo-600 px-4 py-2 text-sm font-medium hover:bg-indigo-500 disabled:opacity-50"
              >
                Send
              </button>
            )}
          </div>
          {lastUsage && (
            <div className="mx-auto mt-2 max-w-2xl text-xs text-neutral-600">
              last turn — prompt {lastUsage.prompt_tokens} · completion {lastUsage.completion_tokens} · total{" "}
              {lastUsage.total_tokens} tokens
            </div>
          )}
        </form>
      </main>
    </div>
  );
}
