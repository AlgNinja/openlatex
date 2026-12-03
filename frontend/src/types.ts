export interface User {
  id: string;
  email: string;
  username: string;
}

export interface SessionInfo {
  session_id: string;
  user_id: string;
  user_agent: string;
  ip_address: string;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
  current: boolean;
}

export interface DocumentItem {
  id: string;
  title: string;
  content?: string;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface CompileResult {
  success: boolean;
  pdf_base64?: string;
  log: string;
  error?: string;
}
