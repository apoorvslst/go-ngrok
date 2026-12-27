import React from 'react';
import { DOC_ITEMS, DOC_PAGES } from '../data/docsContent.jsx';

export default function DocArticlePage({ docId, onNavigate }) {
  const page = DOC_PAGES[docId] || DOC_PAGES.introduction;
  const idx = DOC_ITEMS.findIndex((d) => d.id === docId);
  const prevDoc = idx > 0 ? DOC_ITEMS[idx - 1] : null;
  const nextDoc = idx >= 0 && idx < DOC_ITEMS.length - 1 ? DOC_ITEMS[idx + 1] : null;

  return (
    <article>
      <h1 className="doc-title">{page.title}</h1>
      <p className="doc-lead">{page.lead}</p>

      {page.sections.map((sec) => (
        <section key={sec.id} id={sec.id} className="doc-section">
          <h2 className="doc-h2">{sec.heading}</h2>
          {sec.content}
        </section>
      ))}

      <nav className="doc-pager" aria-label="Page pagination">
        {prevDoc ? (
          <button
            type="button"
            className="pager-btn"
            onClick={() => onNavigate(`doc:${prevDoc.id}`)}
          >
            <div className="pager-label">Previous</div>
            <div className="pager-title">{prevDoc.title}</div>
          </button>
        ) : (
          <div />
        )}

        {nextDoc && (
          <button
            type="button"
            className="pager-btn"
            style={{ textAlign: 'right' }}
            onClick={() => onNavigate(`doc:${nextDoc.id}`)}
          >
            <div className="pager-label">Next</div>
            <div className="pager-title">{nextDoc.title}</div>
          </button>
        )}
      </nav>
    </article>
  );
}
