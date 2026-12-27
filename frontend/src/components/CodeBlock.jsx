import React, { useState } from 'react';

export default function CodeBlock({ label = 'gorok-session', code }) {
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    try {
      const cleanCopy = String(code || '')
        .split('\n')
        .map((line) => (line.startsWith('$ ') ? line.slice(2) : line))
        .join('\n');
      await navigator.clipboard.writeText(cleanCopy);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      setCopied(false);
    }
  };

  const lines = String(code || '').split('\n');

  return (
    <div className="terminal">
      <div className="terminal-head">
        <div className="terminal-head-left">
          <span className="terminal-dots" aria-hidden="true">
            <span className="dot-r" />
            <span className="dot-y" />
            <span className="dot-g" />
          </span>
          <span>{label}</span>
        </div>
        <button type="button" className="terminal-copy" onClick={handleCopy}>
          {copied ? 'Copied' : 'Copy'}
        </button>
      </div>
      <pre>
        {lines.map((line, i) => {
          const isLast = i === lines.length - 1;
          if (line.startsWith('$ ')) {
            return (
              <React.Fragment key={i}>
                <span className="terminal-prompt">$ </span>
                {line.slice(2)}
                {!isLast && '\n'}
              </React.Fragment>
            );
          }
          if (line.trim().startsWith('#')) {
            return (
              <React.Fragment key={i}>
                <span className="terminal-comment">{line}</span>
                {!isLast && '\n'}
              </React.Fragment>
            );
          }
          return (
            <React.Fragment key={i}>
              {line}
              {!isLast && '\n'}
            </React.Fragment>
          );
        })}
      </pre>
    </div>
  );
}
