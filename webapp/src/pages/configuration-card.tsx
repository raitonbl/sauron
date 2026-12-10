import type { JSX, ReactNode } from "react";
import { EntryValue } from "../components/entry-value";
import { Icon, type IconName } from "../components/icon";
import { type ConfigurationSection, NOTES } from "../lib/configuration";

interface ConfigurationCardProps {
  section: ConfigurationSection;
  icon?: IconName;
  heading?: "h2" | "h3";
  className?: string;
  children?: ReactNode;
}

export function ConfigurationCard({
  section,
  icon,
  heading: Heading = "h2",
  className = "",
  children,
}: ConfigurationCardProps): JSX.Element {
  return (
    <section className={`configuration-card ${className}`.trim()}>
      <Heading className="configuration-card-title">
        {icon !== undefined && (
          <span className="configuration-card-icon">
            <Icon name={icon} size={16} />
          </span>
        )}
        {section.title}
      </Heading>
      <dl className="configuration-rows">
        {section.rows.map((row) => (
          <div key={row.key} className="configuration-row">
            <dt>{row.label}</dt>
            <dd>
              <EntryValue entry={row.entry} />
              {(row.note ?? NOTES[row.key]) !== undefined && (
                <span className="configuration-note">{row.note ?? NOTES[row.key]}</span>
              )}
            </dd>
          </div>
        ))}
        {children}
      </dl>
    </section>
  );
}
