import { useCallback, useEffect, useRef, useState } from 'react';
import { api } from './api';
import { AuthPage } from './components/AuthPage';
import { DocumentSidebar } from './components/DocumentSidebar';
import { LatexEditor, type LatexEditorHandle } from './components/LatexEditor';
import { PdfPreview } from './components/PdfPreview';
import { SessionsModal } from './components/SessionsModal';
import { Toolbar } from './components/Toolbar';
import { TopNav } from './components/TopNav';
import type { DocumentItem, User } from './types';

// Convert base64-encoded PDF bytes from the compiler into a Uint8Array for PDF.js.
function base64ToBytes(b64: string): Uint8Array {
  const byteChars = atob(b64);
  const byteNumbers = new Uint8Array(byteChars.length);
  for (let i = 0; i < byteChars.length; i++) {
    byteNumbers[i] = byteChars.charCodeAt(i);
  }
  return byteNumbers;
}

export function App() {
  const [user, setUser] = useState<User | null>(null);
  const [checkingAuth, setCheckingAuth] = useState(true);

  const [documents, setDocuments] = useState<DocumentItem[]>([]);
  const [activeDoc, setActiveDoc] = useState<DocumentItem | null>(null);
  const [title, setTitle] = useState('');
  const [content, setContent] = useState('');
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveMessage, setSaveMessage] = useState('');
  const [conflictDoc, setConflictDoc] = useState<DocumentItem | null>(null);

  const [compiling, setCompiling] = useState(false);
  const [autoCompile, setAutoCompile] = useState(true);
  const [pdfBytes, setPdfBytes] = useState<Uint8Array | null>(null);
  const [compileLog, setCompileLog] = useState('');
  const [compileError, setCompileError] = useState('');
  const [showLog, setShowLog] = useState(false);
  const [exporting, setExporting] = useState(false);

  const [sidebarOpen, setSidebarOpen] = useState(true);
  const [sessionsOpen, setSessionsOpen] = useState(false);

  const editorRef = useRef<LatexEditorHandle | null>(null);

  const runCompile = useCallback(async (sourceToCompile: string) => {
    if (!sourceToCompile.trim()) return;
    setCompiling(true);
    setCompileError('');
    try {
      const res = await api.compile(sourceToCompile);
      setCompileLog(res.log || '');
      if (res.success && res.pdf_base64) {
        setPdfBytes(base64ToBytes(res.pdf_base64));
      } else {
        setCompileError(res.error || 'Compilation failed');
        setShowLog(true);
      }
    } catch (err) {
      setCompileError(err instanceof Error ? err.message : 'Compile request failed');
    } finally {
      setCompiling(false);
    }
  }, []);

  const openDocument = useCallback(
    async (id: string) => {
      const res = await api.getDocument(id);
      setActiveDoc(res.document);
      setTitle(res.document.title);
      setContent(res.document.content ?? '');
      setDirty(false);
      setConflictDoc(null);
      setSaveMessage('');
      void runCompile(res.document.content ?? '');
    },
    [runCompile],
  );

  const loadWorkspace = useCallback(async () => {
    const res = await api.listDocuments();
    setDocuments(res.documents);
    if (res.documents.length > 0) {
      await openDocument(res.documents[0].id);
    } else {
      const created = await api.createDocument('Untitled Document');
      setDocuments([created.document]);
      await openDocument(created.document.id);
    }
  }, [openDocument]);

  useEffect(() => {
    (async () => {
      try {
        const res = await api.me();
        setUser(res.user);
        await loadWorkspace();
      } catch {
        setUser(null);
      } finally {
        setCheckingAuth(false);
      }
    })();
  }, [loadWorkspace]);

  // Debounced auto-compile: waits 1.2s after the user stops typing before compiling.
  useEffect(() => {
    if (!user || !activeDoc || !autoCompile) return;
    const timer = window.setTimeout(() => void runCompile(content), 1200);
    return () => window.clearTimeout(timer);
  }, [content, autoCompile, user, activeDoc, runCompile]);

  const handleSave = useCallback(
    async (forceVersion?: number) => {
      if (!activeDoc) return;
      setSaving(true);
      setSaveMessage('');
      try {
        const res = await api.updateDocument(activeDoc.id, {
          title,
          content,
          version: forceVersion ?? activeDoc.version,
        });
        setActiveDoc(res.document);
        setDirty(false);
        setConflictDoc(null);
        setSaveMessage('Saved');
        setDocuments((prev) =>
          prev.map((d) =>
            d.id === res.document.id
              ? { ...d, title: res.document.title, version: res.document.version, updated_at: res.document.updated_at }
              : d,
          ),
        );
      } catch (err) {
        const apiErr = err as Error & { status?: number; data?: { document?: DocumentItem } };
        if (apiErr.status === 409 && apiErr.data?.document) {
          setConflictDoc(apiErr.data.document);
        } else {
          setSaveMessage(apiErr.message || 'Save failed');
        }
      } finally {
        setSaving(false);
      }
    },
    [activeDoc, title, content],
  );

  async function handleCreateDoc() {
    const res = await api.createDocument(`Document ${documents.length + 1}`);
    setDocuments((prev) => [res.document, ...prev]);
    await openDocument(res.document.id);
  }

  async function handleDeleteDoc(id: string) {
    if (!window.confirm('Delete this document permanently?')) return;
    await api.deleteDocument(id);
    const remaining = documents.filter((d) => d.id !== id);
    setDocuments(remaining);
    if (activeDoc?.id === id) {
      if (remaining.length > 0) {
        await openDocument(remaining[0].id);
      } else {
        const created = await api.createDocument('Untitled Document');
        setDocuments([created.document]);
        await openDocument(created.document.id);
      }
    }
  }

  async function handleExportPDF() {
    if (!activeDoc) return;
    setExporting(true);
    try {
      await api.exportPDF(activeDoc.id, content, title);
    } catch (err) {
      setCompileError(err instanceof Error ? err.message : 'PDF export failed');
      setShowLog(true);
    } finally {
      setExporting(false);
    }
  }

  function resetAuthState() {
    setUser(null);
    setDocuments([]);
    setActiveDoc(null);
    setPdfBytes(null);
  }

  if (checkingAuth) {
    return <div className="loading-screen">Loading OpenLaTeX...</div>;
  }

  if (!user) {
    return (
      <AuthPage
        onAuthenticated={async (u) => {
          setUser(u);
          await loadWorkspace();
        }}
      />
    );
  }

  return (
    <div className="app-shell">
      <TopNav
        username={user.username}
        title={title}
        dirty={dirty}
        saving={saving}
        saveMessage={saveMessage}
        compiling={compiling}
        exporting={exporting}
        autoCompile={autoCompile}
        onToggleSidebar={() => setSidebarOpen((v) => !v)}
        onTitleChange={(nextTitle) => {
          setTitle(nextTitle);
          setDirty(true);
        }}
        onToggleAutoCompile={setAutoCompile}
        onSave={() => void handleSave()}
        onCompile={() => void runCompile(content)}
        onExportPDF={() => void handleExportPDF()}
        onOpenSessions={() => setSessionsOpen(true)}
        onLogout={() => void api.logout().then(resetAuthState)}
      />

      <Toolbar
        onInsert={(before, after, placeholder) => editorRef.current?.insertSnippet(before, after, placeholder)}
      />

      {conflictDoc && (
        <div className="conflict-banner">
          <span>
            This document was updated in another session (v{conflictDoc.version}). Choose how to resolve:
          </span>
          <div className="conflict-actions">
            <button
              type="button"
              className="btn-secondary"
              onClick={() => {
                setActiveDoc(conflictDoc);
                setTitle(conflictDoc.title);
                setContent(conflictDoc.content ?? '');
                setDirty(false);
                setConflictDoc(null);
              }}
            >
              Load Server Version
            </button>
            <button type="button" className="btn-danger" onClick={() => void handleSave(conflictDoc.version)}>
              Overwrite With Mine
            </button>
          </div>
        </div>
      )}

      <div className="workspace-body">
        {sidebarOpen && (
          <DocumentSidebar
            documents={documents}
            activeDocumentId={activeDoc?.id ?? null}
            onSelect={(id) => void openDocument(id)}
            onCreate={() => void handleCreateDoc()}
            onDelete={(id) => void handleDeleteDoc(id)}
          />
        )}

        <main className="split-panes">
          <section className="editor-pane">
            <LatexEditor
              ref={editorRef}
              value={content}
              onChange={(val) => {
                setContent(val);
                setDirty(true);
                setSaveMessage('');
              }}
              onSaveShortcut={() => void handleSave()}
              onCompileShortcut={() => void runCompile(content)}
            />
          </section>

          <PdfPreview
            pdfBytes={pdfBytes}
            compiling={compiling}
            compileError={compileError}
            compileLog={compileLog}
            showLog={showLog}
            onToggleLog={() => setShowLog((v) => !v)}
          />
        </main>
      </div>

      {sessionsOpen && (
        <SessionsModal
          onClose={() => setSessionsOpen(false)}
          onLoggedOutAll={() => {
            setSessionsOpen(false);
            resetAuthState();
          }}
        />
      )}
    </div>
  );
}

export default App;
