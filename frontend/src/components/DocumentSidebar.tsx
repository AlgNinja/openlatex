import { FilePlus, Trash2 } from 'lucide-react';
import type { DocumentItem } from '../types';

interface DocumentSidebarProps {
  documents: DocumentItem[];
  activeDocumentId: string | null;
  onSelect: (id: string) => void;
  onCreate: () => void;
  onDelete: (id: string) => void;
}

/** Left sidebar listing the signed-in user's saved LaTeX documents. */
export function DocumentSidebar({
  documents,
  activeDocumentId,
  onSelect,
  onCreate,
  onDelete,
}: DocumentSidebarProps) {
  return (
    <aside className="doc-sidebar">
      <div className="sidebar-header">
        <span>Documents</span>
        <button type="button" className="icon-btn" onClick={onCreate} title="New document">
          <FilePlus size={16} />
        </button>
      </div>
      <div className="doc-list">
        {documents.map((doc) => (
          <div
            key={doc.id}
            className={`doc-list-item ${activeDocumentId === doc.id ? 'active' : ''}`}
            onClick={() => onSelect(doc.id)}
          >
            <div className="doc-item-info">
              <span className="doc-item-title">{doc.title}</span>
              <span className="doc-item-date">
                {new Date(doc.updated_at).toLocaleDateString()}
              </span>
            </div>
            <button
              type="button"
              className="doc-delete-btn"
              onClick={(e) => {
                e.stopPropagation();
                onDelete(doc.id);
              }}
              title="Delete document"
            >
              <Trash2 size={14} />
            </button>
          </div>
        ))}
      </div>
    </aside>
  );
}
