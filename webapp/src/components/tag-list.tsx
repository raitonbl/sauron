import { type JSX, useState } from "react";
import { Link } from "./link";

interface TagListProps {
  tags: readonly string[];
}

const SHOWN = 2;

// Each tag links to Home filtered by it. Past two, one "+N more" chip shows the rest.
export function TagList({ tags }: TagListProps): JSX.Element | null {
  const [all, setAll] = useState(false);
  if (tags.length === 0) {
    return null;
  }
  const more = tags.length - SHOWN;
  return (
    <ul aria-label="Tags" className="tag-list">
      {(all ? tags : tags.slice(0, SHOWN)).map((tag) => (
        <li key={tag}>
          <Link to={{ page: "home", tag }} className="tag-link">
            <span className="tag">{tag}</span>
          </Link>
        </li>
      ))}
      {more > 0 && !all && (
        <li>
          <button type="button" className="tag-more" onClick={() => setAll(true)}>
            +{more} more
            <span className="visually-hidden"> tags: {tags.slice(SHOWN).join(", ")}</span>
          </button>
        </li>
      )}
    </ul>
  );
}
