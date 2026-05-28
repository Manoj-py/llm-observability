export interface Conversation {
  id: string;
  title: string;
  status: "active" | "cancelled" | "archived";
  provider: string;
  model: string;
  created_at: string;
  updated_at: string;
}

export interface Message {
  id: string;
  conversation_id: string;
  role: "user" | "assistant" | "system";
  content: string;
  seq: number;
  token_count: number;
  created_at: string;
}

export interface Usage {
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
}

export interface ProviderInfo {
  name: string;
  model: string;
  default: boolean;
}
