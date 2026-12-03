interface SnippetButton {
  label: string;
  title: string;
  before: string;
  after?: string;
  placeholder?: string;
}

interface ToolbarGroup {
  name: string;
  items: SnippetButton[];
}

const TOOLBAR_GROUPS: ToolbarGroup[] = [
  {
    name: 'Structure',
    items: [
      { label: '§ Sec', title: 'Section', before: '\\section{', after: '}', placeholder: 'Title' },
      { label: '§§ Sub', title: 'Subsection', before: '\\subsection{', after: '}', placeholder: 'Subtitle' },
      { label: 'B', title: 'Bold (\\textbf)', before: '\\textbf{', after: '}', placeholder: 'text' },
      { label: 'I', title: 'Italic (\\textit)', before: '\\textit{', after: '}', placeholder: 'text' },
      { label: 'U', title: 'Underline', before: '\\underline{', after: '}', placeholder: 'text' },
      { label: 'Emph', title: 'Emphasis', before: '\\emph{', after: '}', placeholder: 'text' },
    ],
  },
  {
    name: 'Environments',
    items: [
      {
        label: '• List',
        title: 'Bulleted List (itemize)',
        before: '\\begin{itemize}\n  \\item ',
        after: '\n\\end{itemize}',
        placeholder: 'First item',
      },
      {
        label: '1. Enum',
        title: 'Numbered List (enumerate)',
        before: '\\begin{enumerate}\n  \\item ',
        after: '\n\\end{enumerate}',
        placeholder: 'First item',
      },
      {
        label: 'Table',
        title: 'Table environment',
        before: '\\begin{table}[h]\n  \\centering\n  \\begin{tabular}{|l|c|r|}\n    \\hline\n    ',
        after: ' & B & C \\\\\n    \\hline\n  \\end{tabular}\n  \\caption{Caption}\n\\end{table}',
        placeholder: 'A',
      },
      {
        label: 'Figure',
        title: 'Figure environment',
        before: '\\begin{figure}[h]\n  \\centering\n  % \\includegraphics[width=0.8\\linewidth]{',
        after: '}\n  \\caption{Caption}\n\\end{figure}',
        placeholder: 'image.png',
      },
      {
        label: 'Align',
        title: 'Align math environment',
        before: '\\begin{align}\n  ',
        after: '\n\\end{align}',
        placeholder: 'a &= b + c',
      },
    ],
  },
  {
    name: 'Math',
    items: [
      { label: '$x$', title: 'Inline Math', before: '$', after: '$', placeholder: 'x' },
      { label: '\\[ \\]', title: 'Display Math', before: '\\[\n  ', after: '\n\\]', placeholder: 'E = mc^2' },
      { label: 'a/b', title: 'Fraction', before: '\\frac{', after: '}{b}', placeholder: 'a' },
      { label: '√x', title: 'Square Root', before: '\\sqrt{', after: '}', placeholder: 'x' },
      { label: '∑', title: 'Summation', before: '\\sum_{', after: '}^{n}', placeholder: 'i=1' },
      { label: '∫', title: 'Integral', before: '\\int_{', after: '}^{b} f(x)\\,dx', placeholder: 'a' },
      { label: 'xⁿ', title: 'Superscript', before: '^{', after: '}', placeholder: 'n' },
      { label: 'xₙ', title: 'Subscript', before: '_{', after: '}', placeholder: 'i' },
    ],
  },
  {
    name: 'Symbols & Refs',
    items: [
      { label: 'α', title: 'Alpha', before: '\\alpha' },
      { label: 'β', title: 'Beta', before: '\\beta' },
      { label: 'θ', title: 'Theta', before: '\\theta' },
      { label: '∞', title: 'Infinity', before: '\\infty' },
      { label: '≤', title: 'Less or equal', before: '\\le ' },
      { label: '≥', title: 'Greater or equal', before: '\\ge ' },
      { label: '≠', title: 'Not equal', before: '\\neq ' },
      { label: 'Cite', title: 'Citation', before: '\\cite{', after: '}', placeholder: 'key' },
      { label: 'Ref', title: 'Reference', before: '\\ref{', after: '}', placeholder: 'label' },
      { label: 'Label', title: 'Label', before: '\\label{', after: '}', placeholder: 'sec:intro' },
    ],
  },
];

interface ToolbarProps {
  onInsert: (before: string, after?: string, placeholder?: string) => void;
}

export function Toolbar({ onInsert }: ToolbarProps) {
  return (
    <div className="tex-toolbar" role="toolbar" aria-label="LaTeX quick-insert toolbar">
      {TOOLBAR_GROUPS.map((group) => (
        <div key={group.name} className="tex-toolbar-group">
          <span className="tex-toolbar-label">{group.name}</span>
          <div className="tex-toolbar-buttons">
            {group.items.map((item) => (
              <button
                key={item.title}
                type="button"
                className="tex-btn"
                title={item.title}
                onClick={() => onInsert(item.before, item.after, item.placeholder)}
              >
                {item.label}
              </button>
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}
