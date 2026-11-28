import { type JSX, useId, useState } from "react";
import type { VocabularySentence } from "../api/types";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { splitSentence } from "../lib/sentence";

interface VocabularySentenceRowProps {
  sentence: VocabularySentence;
}

export function VocabularySentenceRow({ sentence }: VocabularySentenceRowProps): JSX.Element {
  const [open, setOpen] = useState(false);
  const detailsId = useId();
  const parts = splitSentence(sentence.text);
  const copy = (): void => {
    void navigator.clipboard.writeText(`${sentence.keyword} ${sentence.text}`);
  };

  return (
    <li className="sentence">
      <div className="sentence-line">
        <span className="sentence-keyword">{sentence.keyword}</span>
        <span className="sentence-text">
          {parts.map((p, i) =>
            p.kind === "text" ? (
              // biome-ignore lint/suspicious/noArrayIndexKey: parts have no identity but their place.
              <span key={i}>{p.value}</span>
            ) : (
              // biome-ignore lint/suspicious/noArrayIndexKey: parts have no identity but their place.
              <span key={i} className="sentence-placeholder">{`{${p.name}}`}</span>
            ),
          )}
        </span>
        <span className="pill">{sentence.source}</span>
        <button
          type="button"
          className="icon-button"
          aria-expanded={open}
          aria-controls={detailsId}
          aria-label={open ? "Hide details" : "Show details"}
          onClick={() => setOpen((o) => !o)}
        >
          <Icon name="chevron" />
        </button>
        <button
          type="button"
          className="icon-button"
          aria-label="Copy this sentence"
          onClick={copy}
        >
          <Icon name="copy" />
        </button>
      </div>
      {open && (
        <div id={detailsId} className="sentence-details">
          <p>{sentence.description}</p>
          {sentence.parameters.length > 0 && (
            <ul className="sentence-parameters">
              {sentence.parameters.map((p, i) => (
                // biome-ignore lint/suspicious/noArrayIndexKey: two parameters may share a name.
                <li key={i}>
                  <code className="sentence-placeholder">{`{${p.name}}`}</code>{" "}
                  <Link to={{ page: "vocabulary-types" }}>{p.type}</Link>
                </li>
              ))}
            </ul>
          )}
          {sentence.block?.columns !== undefined && (
            <table className="sentence-columns">
              <thead>
                <tr>
                  <th scope="col">Column</th>
                  <th scope="col">Type</th>
                  <th scope="col">Required</th>
                </tr>
              </thead>
              <tbody>
                {sentence.block.columns.map((c) => (
                  <tr key={c.name}>
                    <td>
                      <code>{c.name}</code>
                    </td>
                    <td>{c.type}</td>
                    <td>{c.required ? "required" : ""}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          <p className="sentence-example-label">EXAMPLE</p>
          <pre className="sentence-example">{`${sentence.keyword} ${sentence.example}`}</pre>
        </div>
      )}
    </li>
  );
}
