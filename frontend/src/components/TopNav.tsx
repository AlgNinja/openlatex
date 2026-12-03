import { Download, FileText, FolderOpen, LogOut, Play, Save, Shield } from 'lucide-react';

interface TopNavProps {
  username: string;
  title: string;
  dirty: boolean;
  saving: boolean;
  saveMessage: string;
  compiling: boolean;
  exporting: boolean;
  autoCompile: boolean;
  onToggleSidebar: () => void;
  onTitleChange: (nextTitle: string) => void;
  onToggleAutoCompile: (enabled: boolean) => void;
  onSave: () => void;
  onCompile: () => void;
  onExportPDF: () => void;
  onOpenSessions: () => void;
  onLogout: () => void;
}

/** Top navigation bar with document title, save/compile/export actions, and session controls. */
export function TopNav({
  username,
  title,
  dirty,
  saving,
  saveMessage,
  compiling,
  exporting,
  autoCompile,
  onToggleSidebar,
  onTitleChange,
  onToggleAutoCompile,
  onSave,
  onCompile,
  onExportPDF,
  onOpenSessions,
  onLogout,
}: TopNavProps) {
  return (
    <header className="top-nav">
      <div className="top-nav-left">
        <button
          type="button"
          className="icon-btn"
          onClick={onToggleSidebar}
          title="Toggle documents sidebar"
        >
          <FolderOpen size={18} />
        </button>
        <span className="brand">
          <FileText size={18} />
          OpenLaTeX
        </span>
        <input
          type="text"
          className="doc-title-input"
          value={title}
          onChange={(e) => onTitleChange(e.target.value)}
          aria-label="Document title"
        />
        {dirty && <span className="dirty-pill">Unsaved</span>}
        {!dirty && saveMessage && <span className="saved-pill">{saveMessage}</span>}
      </div>

      <div className="top-nav-actions">
        <label className="auto-compile-toggle" title="Automatically recompile after typing">
          <input
            type="checkbox"
            checked={autoCompile}
            onChange={(e) => onToggleAutoCompile(e.target.checked)}
          />
          <span>Auto-compile</span>
        </label>

        <button
          type="button"
          className="btn-secondary"
          onClick={onSave}
          disabled={saving}
          title="Save document (Ctrl+S)"
        >
          <Save size={15} />
          {saving ? 'Saving...' : 'Save'}
        </button>

        <button
          type="button"
          className="btn-primary"
          onClick={onCompile}
          disabled={compiling}
          title="Compile LaTeX (Ctrl+Enter)"
        >
          <Play size={15} />
          {compiling ? 'Compiling...' : 'Compile'}
        </button>

        <button
          type="button"
          className="btn-accent"
          onClick={onExportPDF}
          disabled={exporting}
          title="Export as PDF"
        >
          <Download size={15} />
          {exporting ? 'Exporting...' : 'Export PDF'}
        </button>

        <button
          type="button"
          className="icon-btn"
          onClick={onOpenSessions}
          title={`Active sessions (${username})`}
        >
          <Shield size={17} />
        </button>

        <button type="button" className="icon-btn" onClick={onLogout} title="Sign out">
          <LogOut size={17} />
        </button>
      </div>
    </header>
  );
}
