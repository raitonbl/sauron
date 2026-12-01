import type { JSX } from "react";
import { Link } from "./link";

interface TagListProps {
  tags: readonly string[];
}

// Each tag links to Home filtered by it.
export function TagList({ tags }: TagListProps): JSX.Element | null {
  if (tags.length === 0) {
    return null;
  }
  return (
    <ul aria-label="Tags" className="tag-list">
      {tags.map((tag) => (
        <li key={tag}>
          <Link to={{ page: "home", tag }} className="tag-link">
            <span className="tag">{tag}</span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
