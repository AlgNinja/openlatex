import { forwardRef, useEffect, useImperativeHandle, useRef } from 'react';
import { basicSetup } from 'codemirror';
import { EditorState } from '@codemirror/state';
import { EditorView, keymap } from '@codemirror/view';
import { indentWithTab } from '@codemirror/commands';
import { StreamLanguage } from '@codemirror/language';
import { stex } from '@codemirror/legacy-modes/mode/stex';
import { oneDark } from '@codemirror/theme-one-dark';

export interface LatexEditorHandle {
  insertSnippet: (before: string, after?: string, placeholder?: string) => void;
}

interface LatexEditorProps {
  value: string;
  onChange: (value: string) => void;
  onSaveShortcut?: () => void;
  onCompileShortcut?: () => void;
}

export const LatexEditor = forwardRef<LatexEditorHandle, LatexEditorProps>(function LatexEditor(
  { value, onChange, onSaveShortcut, onCompileShortcut },
  ref,
) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const viewRef = useRef<EditorView | null>(null);
  const onChangeRef = useRef(onChange);
  const onSaveRef = useRef(onSaveShortcut);
  const onCompileRef = useRef(onCompileShortcut);
  const isExternalSync = useRef(false);

  onChangeRef.current = onChange;
  onSaveRef.current = onSaveShortcut;
  onCompileRef.current = onCompileShortcut;

  useImperativeHandle(ref, () => ({
    insertSnippet(before: string, after = '', placeholder = '') {
      const view = viewRef.current;
      if (!view) return;

      const { from, to } = view.state.selection.main;
      const selected = view.state.sliceDoc(from, to);
      const inner = selected || placeholder;
      const insertText = `${before}${inner}${after}`;

      const cursorStart = from + before.length;
      const cursorEnd = cursorStart + inner.length;

      view.dispatch({
        changes: { from, to, insert: insertText },
        selection: { anchor: cursorStart, head: cursorEnd },
      });
      view.focus();
    },
  }));

  useEffect(() => {
    if (!containerRef.current) return;

    const shortcutKeymap = keymap.of([
      indentWithTab,
      {
        key: 'Mod-s',
        preventDefault: true,
        run: () => {
          onSaveRef.current?.();
          return true;
        },
      },
      {
        key: 'Mod-Enter',
        preventDefault: true,
        run: () => {
          onCompileRef.current?.();
          return true;
        },
      },
    ]);

    const state = EditorState.create({
      doc: value,
      extensions: [
        basicSetup,
        shortcutKeymap,
        StreamLanguage.define(stex),
        oneDark,
        EditorView.lineWrapping,
        EditorView.updateListener.of((update) => {
          if (update.docChanged && !isExternalSync.current) {
            onChangeRef.current(update.state.doc.toString());
          }
        }),
        EditorView.theme({
          '&': { height: '100%', fontSize: '14px' },
          '.cm-scroller': {
            overflow: 'auto',
            fontFamily: '"JetBrains Mono", "Fira Code", Consolas, monospace',
          },
        }),
      ],
    });

    const view = new EditorView({
      state,
      parent: containerRef.current,
    });
    viewRef.current = view;

    return () => {
      view.destroy();
      viewRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    const currentDoc = view.state.doc.toString();
    if (currentDoc !== value) {
      isExternalSync.current = true;
      view.dispatch({
        changes: { from: 0, to: currentDoc.length, insert: value },
      });
      isExternalSync.current = false;
    }
  }, [value]);

  return <div ref={containerRef} className="editor-codemirror" />;
});
