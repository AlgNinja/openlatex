import { useEffect, useState } from 'react';
import { Monitor, Trash2, X } from 'lucide-react';
import { api } from '../api';
import type { SessionInfo } from '../types';

interface SessionsModalProps {
  onClose: () => void;
  onLoggedOutAll: () => void;
}

export function SessionsModal({ onClose, onLoggedOutAll }: SessionsModalProps) {
  const [sessions, setSessions] = useState<SessionInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  async function loadSessions() {
    setLoading(true);
    setError('');
    try {
      const res = await api.listSessions();
      setSessions(res.sessions);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load sessions');
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void loadSessions();
  }, []);

  async function handleRevoke(id: string, isCurrent: boolean) {
    try {
      await api.revokeSession(id);
      if (isCurrent) {
        onLoggedOutAll();
        return;
      }
      setSessions((prev) => prev.filter((s) => s.session_id !== id));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to revoke session');
    }
  }

  async function handleLogoutAll() {
    try {
      await api.logoutAll();
      onLoggedOutAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to log out all sessions');
    }
  }

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal-card" onClick={(e) => e.stopPropagation()}>
        <div className="modal-header">
          <h2>Active Sessions</h2>
          <button type="button" className="icon-btn" onClick={onClose} aria-label="Close">
            <X size={18} />
          </button>
        </div>

        <p className="modal-subtitle">
          You can stay signed in across multiple devices and tabs simultaneously. Revoke any session below.
        </p>

        {error && <div className="auth-error">{error}</div>}

        <div className="sessions-list">
          {loading ? (
            <div className="muted-text">Loading sessions...</div>
          ) : (
            sessions.map((s) => (
              <div key={s.session_id} className="session-row">
                <div className="session-meta">
                  <div className="session-title">
                    <Monitor size={15} />
                    <span>{s.ip_address || 'Unknown IP'}</span>
                    {s.current && <span className="badge-current">Current</span>}
                  </div>
                  <div className="session-ua" title={s.user_agent}>
                    {s.user_agent || 'Unknown browser'}
                  </div>
                  <div className="session-time">
                    Last active: {new Date(s.last_seen_at).toLocaleString()}
                  </div>
                </div>
                <button
                  type="button"
                  className="btn-danger-ghost"
                  onClick={() => handleRevoke(s.session_id, s.current)}
                  title="Revoke this session"
                >
                  <Trash2 size={15} />
                </button>
              </div>
            ))
          )}
        </div>

        <div className="modal-footer">
          <button type="button" className="btn-danger" onClick={handleLogoutAll}>
            Sign Out All Devices
          </button>
          <button type="button" className="btn-secondary" onClick={onClose}>
            Done
          </button>
        </div>
      </div>
    </div>
  );
}
