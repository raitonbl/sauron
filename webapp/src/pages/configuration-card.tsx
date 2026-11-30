import type { JSX, ReactNode } from "react";
import { EntryValue } from "../components/entry-value";
import { Icon, type IconName } from "../components/icon";
import type { ConfigurationSection } from "../lib/configuration";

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
            <Icon name={icon} size={20} />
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
              {row.key === "execution.commands.environment" && (
                <span className="configuration-note">
                  Names only. Their values are never shown.
                </span>
              )}
            </dd>
          </div>
        ))}
        {children}
      </dl>
    </section>
  );
}
