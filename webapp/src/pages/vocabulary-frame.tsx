import { type JSX, type ReactNode, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Vocabulary } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { useResource } from "../hooks/use-resource";

type Format = "json" | "yaml";

interface VocabularyFrameProps {
  client: ApiClient;
  tab: "sentences" | "types";
  filters: (vocabulary: Vocabulary) => ReactNode;
  render: (vocabulary: Vocabulary) => ReactNode;
}

// A temporary link on an object URL: the content security policy allows no outside download.
function saveText(name: string, text: string, type: string): void {
  const url = URL.createObjectURL(new Blob([text], { type }));
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.append(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

export function VocabularyFrame({
  client,
  tab,
  filters,
  render,
}: VocabularyFrameProps): JSX.Element {
  const vocabulary = useResource("vocabulary", () => client.getVocabulary());
  const [downloadError, setDownloadError] = useState<unknown>();

  const download = (format: Format): void => {
    setDownloadError(undefined);
    client
      .getVocabularyText(format)
      .then(
        (text) => saveText(`vocabulary.${format}`, text, `application/${format}`),
        setDownloadError,
      );
  };

  return (
    <div className="vocabulary">
      <header className="vocabulary-header">
        <div className="vocabulary-heading">
          <h1 className="page-title">Vocabulary</h1>
          <p className="page-lead">
            Every sentence a scenario can use, and the values that fit in them.
          </p>
          {vocabulary.status === "ready" && (
            <ul className="vocabulary-pills" aria-label="What this vocabulary is for">
              <li className="pill">{vocabulary.value.metadata.cli.version}</li>
              <li className="pill">repository: {vocabulary.value.metadata.repository}</li>
              <li className="pill">engine: {vocabulary.value.metadata.engine}</li>
            </ul>
          )}
        </div>
        <div className="vocabulary-downloads">
          <button type="button" className="button" onClick={() => download("json")}>
            <Icon name="download" />
            JSON
          </button>
          <button type="button" className="button" onClick={() => download("yaml")}>
            <Icon name="download" />
            YAML
          </button>
        </div>
      </header>
      <section className="vocabulary-body">
        {downloadError !== undefined && <ErrorNotice error={downloadError} />}
        <div className="vocabulary-toolbar">
          <nav className="vocabulary-tabs" aria-label="Vocabulary">
            <Link
              to={{ page: "vocabulary" }}
              className="vocabulary-tab"
              current={tab === "sentences" ? "page" : undefined}
            >
              Sentences
            </Link>
            <Link
              to={{ page: "vocabulary-types" }}
              className="vocabulary-tab"
              current={tab === "types" ? "page" : undefined}
            >
              Types and values
            </Link>
          </nav>
          {vocabulary.status === "ready" && filters(vocabulary.value)}
        </div>
        {vocabulary.status === "failed" && <ErrorNotice error={vocabulary.error} />}
        {vocabulary.status === "ready" && render(vocabulary.value)}
      </section>
    </div>
  );
}
