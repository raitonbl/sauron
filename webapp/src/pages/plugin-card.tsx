import { type JSX, useId, useState } from "react";
import type { Plugin } from "../api/types";
import { EntryValue } from "../components/entry-value";
import { Icon } from "../components/icon";

interface PluginCardProps {
  plugin: Plugin;
}

export function PluginCard({ plugin }: PluginCardProps): JSX.Element {
  const [open, setOpen] = useState(false);
  const settingsId = useId();
  const settings = plugin.setting ?? [];
  const masked = settings.some((s) => s.sensitive === true);
  const toggle = `${open ? "Hide" : "Show"} settings of ${plugin.name}`;

  return (
    <li className="plugin-card">
      <div className="plugin-card-head">
        <h2 className="plugin-card-name">{plugin.name}</h2>
        <span className="pill">{plugin.version}</span>
        {plugin.id !== plugin.name && <code className="plugin-card-id muted">{plugin.id}</code>}
        <button
          type="button"
          className="button plugin-card-toggle"
          aria-expanded={open}
          aria-controls={settingsId}
          onClick={() => setOpen((o) => !o)}
        >
          <Icon name="chevron" />
          {toggle}
        </button>
      </div>
      {plugin.description !== undefined && <p className="muted">{plugin.description}</p>}
      {open && (
        <div id={settingsId} className="plugin-card-settings">
          {settings.length === 0 ? (
            <p className="muted">No settings.</p>
          ) : (
            <dl className="configuration-rows">
              {settings.map((s) => (
                <div key={s.key} className="configuration-row">
                  <dt>
                    <code>{s.key}</code>
                  </dt>
                  <dd>
                    <EntryValue entry={s} />
                  </dd>
                </div>
              ))}
            </dl>
          )}
          {masked && (
            <p className="configuration-note muted">
              Sensitive settings are masked and cannot be revealed here.
            </p>
          )}
        </div>
      )}
    </li>
  );
}
