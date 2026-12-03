import { useEffect, useRef, useState } from 'react';
import { Terminal, ZoomIn, ZoomOut } from 'lucide-react';
import * as pdfjsLib from 'pdfjs-dist';
import pdfWorkerUrl from 'pdfjs-dist/build/pdf.worker.min.mjs?url';

pdfjsLib.GlobalWorkerOptions.workerSrc = pdfWorkerUrl;

interface PdfPreviewProps {
  pdfBytes: Uint8Array | null;
  compiling: boolean;
  compileError: string;
  compileLog: string;
  showLog: boolean;
  onToggleLog: () => void;
}

/** Right-hand pane displaying a clean, scrollable multi-page PDF preview and collapsible logs. */
export function PdfPreview({
  pdfBytes,
  compiling,
  compileError,
  compileLog,
  showLog,
  onToggleLog,
}: PdfPreviewProps) {
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const pagesHostRef = useRef<HTMLDivElement | null>(null);

  const [numPages, setNumPages] = useState(0);
  const [zoom, setZoom] = useState(1);
  const [containerWidth, setContainerWidth] = useState(0);
  const [renderError, setRenderError] = useState('');

  // Track preview pane width so pages automatically fit cleanly without horizontal overflow.
  useEffect(() => {
    const el = scrollRef.current;
    if (!el) return;

    const updateWidth = () => {
      // Subtract horizontal padding (32px total)
      setContainerWidth(Math.max(240, el.clientWidth - 32));
    };
    updateWidth();

    const observer = new ResizeObserver(updateWidth);
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  // Render every page of the PDF onto crisp HiDPI canvases stacked vertically.
  useEffect(() => {
    const host = pagesHostRef.current;
    if (!host) return;

    if (!pdfBytes || containerWidth === 0) {
      host.innerHTML = '';
      setNumPages(0);
      setRenderError('');
      return;
    }

    let cancelled = false;
    let loadingTask: pdfjsLib.PDFDocumentLoadingTask | null = null;
    setRenderError('');

    (async () => {
      try {
        // Clone the Uint8Array because PDF.js transfers the underlying buffer to its worker.
        loadingTask = pdfjsLib.getDocument({ data: pdfBytes.slice() });
        const pdf = await loadingTask.promise;
        if (cancelled) return;

        setNumPages(pdf.numPages);
        const fragment = document.createDocumentFragment();
        const dpr = window.devicePixelRatio || 1;

        for (let pageNum = 1; pageNum <= pdf.numPages; pageNum++) {
          if (cancelled) return;
          const page = await pdf.getPage(pageNum);
          if (cancelled) return;

          const baseViewport = page.getViewport({ scale: 1 });
          const fitScale = (containerWidth / baseViewport.width) * zoom;
          const viewport = page.getViewport({ scale: fitScale });

          const canvas = document.createElement('canvas');
          canvas.className = 'pdf-page-canvas';
          canvas.width = Math.floor(viewport.width * dpr);
          canvas.height = Math.floor(viewport.height * dpr);
          canvas.style.width = `${Math.floor(viewport.width)}px`;
          canvas.style.height = `${Math.floor(viewport.height)}px`;

          const ctx = canvas.getContext('2d');
          if (ctx) {
            ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
            await page.render({ canvasContext: ctx, viewport, canvas }).promise;
          }

          fragment.appendChild(canvas);
        }

        if (!cancelled) {
          host.innerHTML = '';
          host.appendChild(fragment);
        }
      } catch (err) {
        if (!cancelled) {
          setRenderError(err instanceof Error ? err.message : 'Failed to render PDF preview');
        }
      }
    })();

    return () => {
      cancelled = true;
      if (loadingTask) {
        void loadingTask.destroy();
      }
    };
  }, [pdfBytes, containerWidth, zoom]);

  return (
    <section className="preview-pane">
      <div className="preview-header">
        <div className="preview-header-left">
          <span>PDF Preview</span>
          {numPages > 0 && (
            <span className="page-count-badge">
              {numPages} {numPages === 1 ? 'page' : 'pages'}
            </span>
          )}
        </div>

        <div className="preview-header-right">
          {pdfBytes && (
            <div className="zoom-controls">
              <button
                type="button"
                className="icon-btn"
                onClick={() => setZoom((z) => Math.max(0.6, +(z - 0.15).toFixed(2)))}
                title="Zoom out"
              >
                <ZoomOut size={14} />
              </button>
              <button
                type="button"
                className="zoom-reset-btn"
                onClick={() => setZoom(1)}
                title="Reset zoom to fit width"
              >
                {Math.round(zoom * 100)}%
              </button>
              <button
                type="button"
                className="icon-btn"
                onClick={() => setZoom((z) => Math.min(2.2, +(z + 0.15).toFixed(2)))}
                title="Zoom in"
              >
                <ZoomIn size={14} />
              </button>
            </div>
          )}

          {(compileError || renderError) && (
            <span className="compile-error-badge">{compileError || renderError}</span>
          )}
          <button
            type="button"
            className={`btn-log-toggle ${showLog ? 'active' : ''}`}
            onClick={onToggleLog}
          >
            <Terminal size={14} />
            Logs
          </button>
        </div>
      </div>

      <div ref={scrollRef} className="preview-content pdf-scroll-container">
        {pdfBytes ? (
          <div ref={pagesHostRef} className="pdf-pages-stack" />
        ) : (
          <div className="preview-empty">
            {compiling ? 'Compiling LaTeX...' : 'Click Compile to render PDF preview.'}
          </div>
        )}
      </div>

      {showLog && (
        <div className="compile-log-panel">
          <div className="compile-log-header">
            <span>LaTeX Compiler Output</span>
            <button type="button" className="icon-btn" onClick={onToggleLog}>
              ×
            </button>
          </div>
          <pre className="compile-log-pre">{compileLog || 'No compiler output yet.'}</pre>
        </div>
      )}
    </section>
  );
}
