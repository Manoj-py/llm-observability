import type { Conversation, Message, ProviderInfo, Usage } from "./types";

// All calls go through the Next.js rewrite proxy (see next.config.mjs).
const BASE = process.env.CHAT_API_URL || "http://localhost:8080";

async function jsonOrThrow(r: Response) {
  if (!r.ok) {
    let msg = `request failed (${r.status})`;
    try {
      const d = await r.json();
      if (d?.message) msg = d.message;
    } catch {
      /* non-JSON error body */
    }
    throw new Error(msg);
  }
  return r.json();
}

export async function listProviders(): Promise<ProviderInfo[]> {
  const d = await jsonOrThrow(
    await fetch(`${BASE}/v1/providers`, { cache: "no-store" }),
  );
  return d.providers ?? [];
}

export async function listConversations(): Promise<Conversation[]> {
  const d = await jsonOrThrow(
    await fetch(`${BASE}/v1/conversations?limit=100`, { cache: "no-store" }),
  );
  return d.conversations ?? [];
}

export async function createConversation(opts?: {
  provider?: string;
  model?: string;
}): Promise<Conversation> {
  const d = await jsonOrThrow(
    await fetch(`${BASE}/v1/conversations`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(opts ?? {}),
    }),
  );
  return d.conversation;
}

export async function getConversation(
  id: string,
): Promise<{ conversation: Conversation; messages: Message[] }> {
  const d = await jsonOrThrow(
    await fetch(`${BASE}/v1/conversations/${id}`, { cache: "no-store" }),
  );
  return { conversation: d.conversation, messages: d.messages ?? [] };
}

export async function sendMessage(
  id: string,
  content: string,
): Promise<{ message: Message; usage: Usage }> {
  const d = await jsonOrThrow(
    await fetch(`${BASE}/v1/conversations/${id}/messages`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ content }),
    }),
  );
  return { message: d.message, usage: d.usage };
}

export interface StreamHandlers {
  onDelta: (content: string) => void;
  onDone: (data: { message: Message; usage: Usage }) => void;
  onError: (message: string) => void;
  signal?: AbortSignal;
}

// streamMessage opens an SSE stream and dispatches delta/done/error events.
// Aborting `signal` cancels the in-flight generation (server logs it as
// "cancelled").
export async function streamMessage(
  id: string,
  content: string,
  { onDelta, onDone, onError, signal }: StreamHandlers,
): Promise<void> {
  let r: Response;
  try {
    r = await fetch(`${BASE}/v1/conversations/${id}/stream`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ content }),
      signal,
    });
  } catch (e) {
    if ((e as Error).name === "AbortError") return;
    onError((e as Error).message);
    return;
  }
  if (!r.ok || !r.body) {
    onError(`stream failed (${r.status})`);
    return;
  }

  const reader = r.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  try {
    for (; ;) {
      const { done, value } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });

      let sep: number;
      while ((sep = buffer.indexOf("\n\n")) >= 0) {
        const rawEvent = buffer.slice(0, sep);
        buffer = buffer.slice(sep + 2);

        let event = "message";
        let data = "";
        for (const line of rawEvent.split("\n")) {
          if (line.startsWith("event:")) event = line.slice(6).trim();
          else if (line.startsWith("data:")) data += line.slice(5).trim();
        }
        if (!data) continue;

        const parsed = JSON.parse(data);
        if (event === "delta") onDelta(parsed.content ?? "");
        else if (event === "done") onDone(parsed);
        else if (event === "error") onError(parsed.error ?? "stream error");
      }
    }
  } catch (e) {
    if ((e as Error).name === "AbortError") return; // user cancelled
    onError((e as Error).message);
  }
}

export async function cancelConversation(id: string): Promise<Conversation> {
  const d = await jsonOrThrow(
    await fetch(`${BASE}/v1/conversations/${id}/cancel`, { method: "POST" }),
  );
  return d.conversation;
}
