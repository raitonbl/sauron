import { type JSX, useId, useState } from "react";
import type { Plugin } from "../api/types";
import { EntryValue } from "../components/entry-value";
import { Icon } from "../components/icon";
import { IconButton } from "../components/icon-button";

interface PluginCardProps {
  plugin: Plugin;
}

export function PluginCard({ plugin }: PluginCardProps): JSX.Element {
  const [open, setOpen] = useState(false);
  const settingsId = useId();
  const name = plugin.name ?? plugin.id;
  const settings = plugin.setting ?? [];
  const masked = settings.some((s) => s.sensitive === true);

  return (
    <li className={open ? "plugin-card card-open" : "plugin-card"}>
      <div className="plugin-card-head">
        <span className="plugin-card-icon" aria-hidden="true">
          <Icon name="plug" size={18} />
        </span>
        <div className="plugin-card-body">
          <div className="plugin-card-title">
            <h2 className="plugin-card-name">{name}</h2>
            {plugin.version !== undefined && <span className="pill">{plugin.version}</span>}
            {plugin.kind !== undefined && <span className="pill">{plugin.kind}</span>}
          </div>
          <p className="plugin-card-description">{plugin.description ?? "No description"}</p>
        </div>
        <IconButton
          icon={open ? "chevron-up" : "chevron"}
          label={open ? `Hide settings of ${name}` : `Show settings of ${name}`}
          aria-expanded={open}
          aria-controls={settingsId}
          onClick={() => setOpen((o) => !o)}
        />
      </div>
      {open && (
        <div id={settingsId} className="plugin-card-settings">
          <h3 className="plugin-card-settings-title">Settings</h3>
          {settings.length === 0 ? (
            <p className="muted">No settings.</p>
          ) : (
            <dl className="configuration-rows">
              {settings.map((s) => (
                <div key={s.key} className="configuration-row">
                  <dt>{s.key}</dt>
                  <dd>
                    <EntryValue entry={s} />
                  </dd>
                </div>
              ))}
            </dl>
          )}
          {masked && (
            <p className="configuration-note">
              Sensitive settings are masked and cannot be revealed here.
            </p>
          )}
        </div>
      )}
    </li>
  );
}
