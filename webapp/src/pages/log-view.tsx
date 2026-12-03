import type { JSX } from "react";
import type { LogEntry } from "../api/types";
import { Chip } from "../components/chip";
import { FilterInput } from "../components/filter-input";
import { timeOfDay } from "../lib/format";
import type { LevelChip, LogLevel } from "../state/log";

interface LogViewProps {
  scenarioName: string;
  chips: readonly LevelChip[];
  level: LogLevel | undefined;
  onLevel: (level: LogLevel | undefined) => void;
  query: string;
  onQuery: (query: string) => void;
  following: boolean;
  held: number;
  lines: readonly LogEntry[];
}

export function LogView({
  scenarioName,
  chips,
  level,
  onLevel,
  query,
  onQuery,
  following,
  held,
  lines,
}: LogViewProps): JSX.Element {
  return (
    <>
      <section className="record-hero">
        <h1 className="page-title page-title-s">Logs</h1>
        <p className="page-lead page-lead-s">{scenarioName}</p>
      </section>
      <section className="live-section" aria-label="Log">
        <div className="feature-filters">
          <div className="log-filters">
            <div className="chips">
              {chips.map((chip) => (
                <Chip
                  key={chip.label}
                  label={chip.label}
                  count={chip.count}
                  pressed={chip.level === level}
                  onPress={() => onLevel(chip.level)}
                />
              ))}
            </div>
            {following && (
              <p role="status" className="log-following">
                <span aria-hidden="true" className="live-dot" />
                Following new lines
              </p>
            )}
          </div>
          <FilterInput
            label="Search the log"
            value={query}
            onChange={onQuery}
            placeholder="pipeline"
          />
        </div>
        {held === 0 && <p className="muted">No lines yet.</p>}
        {held > 0 && lines.length === 0 && <p className="muted">No line matches.</p>}
        {lines.length > 0 && (
          <ol className="log-lines">
            {lines.map((line, i) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: a line holds no state; a reused element is only redrawn.
              <li key={i} className="log-line">
                <span className="log-time">
                  {line.time === undefined ? "" : timeOfDay(line.time)}
                </span>
                <span className={`log-level log-level-${(line.level ?? "").toLowerCase()}`}>
                  {line.level ?? ""}
                </span>
                <span className="log-message">{line.message ?? ""}</span>
              </li>
            ))}
          </ol>
        )}
      </section>
    </>
  );
}
