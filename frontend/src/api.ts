import type { CompileResult, DocumentItem, SessionInfo, User } from './types';

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set('X-Requested-With', 'OpenLaTeX');
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  const res = await fetch(`/api${path}`, {
    ...init,
    headers,
    credentials: 'include',
  });

  if (!res.ok) {
    let message = `Request failed (${res.status})`;
    let data: unknown = null;
    try {
      data = await res.json();
      if (data && typeof data === 'object' && 'error' in data && typeof (data as { error: unknown }).error === 'string') {
        message = (data as { error: string }).error;
      }
    } catch {
      // ignore non-JSON error body
    }
    const err = new Error(message) as Error & { status?: number; data?: unknown };
    err.status = res.status;
    err.data = data;
    throw err;
  }

  return res.json() as Promise<T>;
}

export const api = {
  me: () => request<{ user: User; session_id: string }>('/auth/me'),

  register: (email: string, username: string, password: string) =>
    request<{ user: User }>('/auth/register', {
      method: 'POST',
      body: JSON.stringify({ email, username, password }),
    }),

  login: (email: string, password: string) =>
    request<{ user: User }>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    }),

  logout: () => request<{ status: string }>('/auth/logout', { method: 'POST' }),

  logoutAll: () => request<{ status: string }>('/auth/logout-all', { method: 'POST' }),

  listSessions: () => request<{ sessions: SessionInfo[] }>('/auth/sessions'),

  revokeSession: (id: string) =>
    request<{ status: string }>(`/auth/sessions/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  listDocuments: () => request<{ documents: DocumentItem[] }>('/documents'),

  getDocument: (id: string) => request<{ document: DocumentItem }>(`/documents/${encodeURIComponent(id)}`),

  createDocument: (title: string, content?: string) =>
    request<{ document: DocumentItem }>('/documents', {
      method: 'POST',
      body: JSON.stringify({ title, content: content ?? '' }),
    }),

  updateDocument: (id: string, payload: { title?: string; content?: string; version?: number }) =>
    request<{ document: DocumentItem }>(`/documents/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),

  deleteDocument: (id: string) =>
    request<{ status: string }>(`/documents/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),

  compile: (source: string) =>
    request<CompileResult>('/compile', {
      method: 'POST',
      body: JSON.stringify({ source }),
    }),

  exportPDF: async (id: string, source: string, title: string): Promise<void> => {
    const res = await fetch(`/api/documents/${encodeURIComponent(id)}/export`, {
      method: 'POST',
      credentials: 'include',
      headers: {
        'Content-Type': 'application/json',
        'X-Requested-With': 'OpenLaTeX',
      },
      body: JSON.stringify({ source }),
    });

    if (!res.ok) {
      let msg = `Export failed (${res.status})`;
      try {
        const data = (await res.json()) as { error?: string };
        if (data.error) msg = data.error;
      } catch {
        // ignore
      }
      throw new Error(msg);
    }

    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${title.trim().replace(/[^a-zA-Z0-9._-]+/g, '_') || 'document'}.pdf`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  },
};
