import React, { useEffect, useState } from 'react';
import { Save } from 'lucide-react';
import { api } from '../api/client';
import type { AppSettings, DriverInfo } from '../types';

export const SettingsPage: React.FC = () => {
  const [settings, setSettings] = useState<AppSettings | null>(null);
  const [drivers, setDrivers] = useState<DriverInfo[]>([]);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);

  useEffect(() => {
    Promise.all([api.getSettings(), api.health()])
      .then(([s, h]) => {
        setSettings(s);
        setDrivers(h.drivers ?? []);
      })
      .catch((e) => setNotice({ ok: false, text: e.message }));
  }, []);

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!settings) return;
    setNotice(null);
    try {
      const updated = await api.saveSettings(settings);
      setSettings(updated);
      setNotice({ ok: true, text: 'Platform settings saved.' });
    } catch (err) {
      setNotice({ ok: false, text: (err as Error).message });
    }
  };

  if (!settings) {
    return <div className="text-sm text-slate-400">Loading settings...</div>;
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-100">Settings</h1>
        <p className="text-sm text-slate-400 mt-1">
          Configure Prometheus endpoint, default timeouts, safety confirmations, and verify active Go driver versions.
        </p>
      </div>

      {notice && (
        <div
          className={`rounded-xl border px-4 py-3 text-sm ${
            notice.ok
              ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
              : 'border-rose-500/30 bg-rose-500/10 text-rose-300'
          }`}
        >
          {notice.text}
        </div>
      )}

      <form onSubmit={handleSave} className="bg-slate-900/90 border border-slate-800 rounded-xl p-6 space-y-4">
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div>
            <label className="block text-xs text-slate-400 mb-1">Prometheus Server URL (for node_exporter)</label>
            <input
              value={settings.prometheus_url}
              onChange={(e) => setSettings({ ...settings, prometheus_url: e.target.value })}
              placeholder="http://prometheus:9090"
              className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm font-mono text-slate-100"
            />
          </div>
          <div>
            <label className="block text-xs text-slate-400 mb-1">Default Connection Timeout (sec)</label>
            <input
              type="number"
              min={1}
              value={settings.default_timeout_sec}
              onChange={(e) => setSettings({ ...settings, default_timeout_sec: Number(e.target.value) })}
              className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-2 text-sm font-mono text-slate-100"
            />
          </div>
        </div>

        <div className="border-t border-slate-800 pt-4">
          <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-400 mb-3">
            Default Server Specifications (Used for Fairness Baseline)
          </h3>
          <div className="grid grid-cols-2 md:grid-cols-3 gap-3">
            <div>
              <label className="block text-xs text-slate-400 mb-1">Cloud Provider</label>
              <input
                value={settings.default_server_specs.cloud_provider}
                onChange={(e) =>
                  setSettings({
                    ...settings,
                    default_server_specs: { ...settings.default_server_specs, cloud_provider: e.target.value },
                  })
                }
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs text-slate-100"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">Region</label>
              <input
                value={settings.default_server_specs.region}
                onChange={(e) =>
                  setSettings({
                    ...settings,
                    default_server_specs: { ...settings.default_server_specs, region: e.target.value },
                  })
                }
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs font-mono text-slate-100"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">Instance Type</label>
              <input
                value={settings.default_server_specs.instance_type}
                onChange={(e) =>
                  setSettings({
                    ...settings,
                    default_server_specs: { ...settings.default_server_specs, instance_type: e.target.value },
                  })
                }
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs font-mono text-slate-100"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">vCPUs</label>
              <input
                type="number"
                min={1}
                value={settings.default_server_specs.vcpus}
                onChange={(e) =>
                  setSettings({
                    ...settings,
                    default_server_specs: { ...settings.default_server_specs, vcpus: Number(e.target.value) },
                  })
                }
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs font-mono text-slate-100"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">RAM (GB)</label>
              <input
                type="number"
                min={1}
                value={settings.default_server_specs.ram_gb}
                onChange={(e) =>
                  setSettings({
                    ...settings,
                    default_server_specs: { ...settings.default_server_specs, ram_gb: Number(e.target.value) },
                  })
                }
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs font-mono text-slate-100"
              />
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">Disk Type</label>
              <input
                value={settings.default_server_specs.disk_type}
                onChange={(e) =>
                  setSettings({
                    ...settings,
                    default_server_specs: { ...settings.default_server_specs, disk_type: e.target.value },
                  })
                }
                className="w-full rounded-lg bg-slate-950 border border-slate-700 px-3 py-1.5 text-xs font-mono text-slate-100"
              />
            </div>
          </div>
        </div>

        <label className="inline-flex items-center gap-2 text-sm text-slate-300">
          <input
            type="checkbox"
            checked={settings.require_drop_confirm}
            onChange={(e) => setSettings({ ...settings, require_drop_confirm: e.target.checked })}
            className="rounded bg-slate-950 border-slate-700"
          />
          Require explicit confirmation before dropping tables or deleting datasets
        </label>

        <div className="flex justify-end">
          <button
            type="submit"
            className="inline-flex items-center gap-2 px-4 py-2 text-sm font-medium rounded-lg bg-indigo-600 hover:bg-indigo-500 text-white"
          >
            <Save className="w-4 h-4" />
            Save Settings
          </button>
        </div>
      </form>

      <div className="bg-slate-900/90 border border-slate-800 rounded-xl p-5 space-y-3">
        <h2 className="text-sm font-semibold text-slate-200">Compiled Go Database Drivers</h2>
        <div className="space-y-2">
          {drivers.map((d) => (
            <div
              key={d.driver_name}
              className="rounded-lg bg-slate-950/70 border border-slate-800 px-4 py-3 flex flex-wrap items-center justify-between gap-2 text-xs"
            >
              <div>
                <div className="font-mono font-semibold text-indigo-300">{d.driver_name}</div>
                {d.notes && <div className="text-slate-400 mt-0.5">{d.notes}</div>}
              </div>
              <span className="font-mono px-2.5 py-1 rounded bg-slate-900 border border-slate-700 text-slate-200">
                {d.driver_version}
              </span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
};

