import { useCallback, useEffect, useMemo, useState } from "react";

import { request } from "../../lib/conversions";
import { WIFI_QR_PASSWORD_KEY } from "../../lib/dev/wifiQr";
import { Button, Notice, Stack, msg } from "./ui";

const fieldCls =
  "w-full rounded-field border border-edge bg-raised px-3 py-2 text-sm text-ink " +
  "placeholder:text-ink-faint focus:border-signal focus:outline-none";

const cardCls = "rounded-lg border border-edge bg-surface p-4";

// ---------------------------------------------------------------------------
// 4. Connected Wi-Fi Password Viewer (Local-only)
// ---------------------------------------------------------------------------

interface WifiNetwork {
  ssid: string;
  ssid_hidden?: boolean;
  interface: string;
  security: string;
  signal_pct: number;
  band: string;
  password: string;
}

interface WifiProfile {
  ssid: string;
  security: string;
  connected: boolean;
}

export function WifiPasswordTool(): React.ReactElement {
  const [connected, setConnected] = useState<WifiNetwork | null>(null);
  const [profiles, setProfiles] = useState<WifiProfile[]>([]);
  const [revealed, setRevealed] = useState(false);
  const [selectedProfile, setSelectedProfile] = useState<{ ssid: string; security: string; password: string } | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [warnings, setWarnings] = useState<string[]>([]);
  const [copied, setCopied] = useState("");
  const [revealing, setRevealing] = useState(false);

  const loadWifi = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const data = await request<{ connected: WifiNetwork | null; profiles: WifiProfile[]; warnings?: string[] }>(
        "/api/v1/suite/wifi",
      );
      setWarnings(data.warnings ?? []);
      setConnected(data.connected ?? null);
      setProfiles(data.profiles ?? []);
    } catch (e) {
      setError(msg(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadWifi();
  }, [loadWifi]);

  async function revealProfile(ssid: string) {
    // One system prompt at a time.
    if (revealing) return;
    setError("");
    setRevealing(true);
    try {
      const data = await request<{ ssid: string; security: string; password: string }>("/api/v1/suite/wifi/reveal", {
        method: "POST",
        body: JSON.stringify({ ssid }),
      });
      setSelectedProfile(data);
    } catch (e) {
      setError(msg(e));
    } finally {
      setRevealing(false);
    }
  }

  function openQrFor(ssid: string, password: string, security: string) {
    // Not in the URL, which the browser history keeps.
    window.sessionStorage.setItem(WIFI_QR_PASSWORD_KEY, password);
    const q = new URLSearchParams({ wifi_ssid: ssid, wifi_sec: security || "WPA" });
    window.location.href = `/tools/qr-generate?${q.toString()}`;
  }

  return (
    <Stack>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="rounded-full border border-edge bg-raised px-3 py-1 text-xs font-medium text-ink-soft">
          Local-only · Never logged or sent to remote servers
        </span>
        <Button onClick={() => void loadWifi()}>{loading ? "Refreshing…" : "Refresh"}</Button>
      </div>

      {error ? <Notice kind="error">{error}</Notice> : null}
      {warnings.map((warning) => (
        <Notice key={warning} kind="error">
          {warning}
        </Notice>
      ))}
      {copied ? <Notice kind="ok">{copied}</Notice> : null}

      <div className={`${cardCls} space-y-3`}>
        <h3 className="text-sm font-semibold text-ink">Currently connected network</h3>
        {connected ? (
          <>
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <div className="text-xl font-bold text-ink">{connected.ssid || "Name hidden by the system"}</div>
              <div className="font-mono text-xs text-ink-soft">
                {connected.interface} · {connected.security || "WPA"}
                {connected.signal_pct > 0 ? ` · Signal ${connected.signal_pct}%` : ""}
              </div>
            </div>
            {connected.password ? (
              <>
              <div className="rounded-field border border-edge bg-raised px-3 py-2.5 font-mono text-sm text-ink">
                {revealed ? connected.password : "••••••••••••••••"}
              </div>
              <div className="flex flex-wrap gap-2">
                <Button onClick={() => setRevealed((v) => !v)}>{revealed ? "Hide password" : "Reveal password"}</Button>
                <Button
                  onClick={() => {
                    void navigator.clipboard.writeText(connected.password);
                    setCopied("Wi-Fi passphrase copied.");
                    window.setTimeout(() => setCopied(""), 2000);
                  }}
                >
                  Copy password
                </Button>
                <Button onClick={() => openQrFor(connected.ssid, connected.password, connected.security)}>
                  Generate Wi-Fi QR
                </Button>
              </div>
              </>
            ) : connected.ssid ? (
              <Button onClick={() => void revealProfile(connected.ssid)}>
                {revealing ? "Waiting for the system…" : "Show saved password"}
              </Button>
            ) : (
              <p className="text-sm text-ink-soft">
                Pick the network in the list below. macOS asks for an administrator password before showing it.
              </p>
            )}
          </>
        ) : (
          <p className="text-sm text-ink-soft">No active Wi-Fi interface detected on this machine.</p>
        )}
      </div>

      {selectedProfile && (
        <div className={`${cardCls} space-y-2`}>
          <div className="flex items-center justify-between">
            <strong>{selectedProfile.ssid}</strong>
            <span className="text-xs text-ink-soft">{selectedProfile.security}</span>
          </div>
          <div className="rounded-field border border-edge bg-raised px-3 py-2 font-mono text-sm">
            {selectedProfile.password || "(empty or open network)"}
          </div>
          <div className="flex gap-2">
            <Button
              onClick={() => {
                void navigator.clipboard.writeText(selectedProfile.password);
                setCopied(`Copied password for ${selectedProfile.ssid}.`);
                window.setTimeout(() => setCopied(""), 2000);
              }}
            >
              Copy
            </Button>
            <Button onClick={() => openQrFor(selectedProfile.ssid, selectedProfile.password, selectedProfile.security)}>
              Generate Wi-Fi QR
            </Button>
          </div>
        </div>
      )}

      {profiles.length > 0 && (
        <div className={`${cardCls} space-y-2`}>
          <h3 className="text-sm font-semibold text-ink">Saved local profiles ({profiles.length})</h3>
          <div className="divide-y divide-edge">
            {profiles.map((p) => (
              <div key={p.ssid} className="flex items-center justify-between py-2 text-sm">
                <div>
                  <span className="font-medium text-ink">{p.ssid}</span>
                  {p.connected && <span className="ml-2 rounded bg-signal/20 px-1.5 py-0.5 text-xs">Connected</span>}
                </div>
                <Button onClick={() => void revealProfile(p.ssid)}>{revealing ? "Waiting…" : "View"}</Button>
              </div>
            ))}
          </div>
        </div>
      )}
    </Stack>
  );
}

// ---------------------------------------------------------------------------
// 5. Network & Diagnostics Suite
// ---------------------------------------------------------------------------

type NetTab = "dns" | "ping" | "traceroute" | "ports" | "local";

export function NetworkToolsTool(): React.ReactElement {
  const [tab, setTab] = useState<NetTab>("dns");
  const [host, setHost] = useState("1.1.1.1");
  const [count, setCount] = useState(4);
  const [portsInput, setPortsInput] = useState("80, 443, 22, 53");
  const [proto, setProto] = useState<"tcp" | "udp">("tcp");
  const [localFilter, setLocalFilter] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const [dnsRes, setDnsRes] = useState<{ host: string; latency_ms: number; records: { type: string; value: string }[] } | null>(null);
  const [pingRes, setPingRes] = useState<{
    host: string;
    resolved_ip: string;
    dns_lookup_ms: number;
    sent: number;
    received: number;
    loss_pct: number;
    min_ms: number;
    avg_ms: number;
    max_ms: number;
    jitter_ms: number;
    raw: string;
  } | null>(null);
  const [traceRes, setTraceRes] = useState<{ host: string; hops: { hop: number; ip: string; rtts: string[] }[]; raw: string } | null>(null);
  const [portRes, setPortRes] = useState<{ port: number; protocol: string; status: string; latency_ms: number }[]>([]);
  const [localPorts, setLocalPorts] = useState<{ protocol: string; address: string; port: number; state: string; pid: number; process: string }[]>([]);

  async function runActive() {
    setBusy(true);
    setError("");
    try {
      if (tab === "dns") {
        setDnsRes(
          await request("/api/v1/suite/network/dns", {
            method: "POST",
            body: JSON.stringify({ host }),
          }),
        );
      } else if (tab === "ping") {
        setPingRes(
          await request("/api/v1/suite/network/ping", {
            method: "POST",
            body: JSON.stringify({ host, count }),
          }),
        );
      } else if (tab === "traceroute") {
        setTraceRes(
          await request("/api/v1/suite/network/traceroute", {
            method: "POST",
            body: JSON.stringify({ host, max_hops: 15 }),
          }),
        );
      } else if (tab === "ports") {
        const parsed = portsInput
          .split(/[,\s]+/)
          .map((s) => Number(s.trim()))
          .filter((n) => Number.isInteger(n) && n > 0 && n <= 65535)
          .slice(0, 20);
        const data = await request<{ results: typeof portRes }>("/api/v1/suite/network/ports", {
          method: "POST",
          body: JSON.stringify({ host, ports: parsed, protocol: proto }),
        });
        setPortRes(data.results ?? []);
      } else {
        const data = await request<{ ports: typeof localPorts }>("/api/v1/suite/network/local-ports");
        setLocalPorts(data.ports ?? []);
      }
    } catch (e) {
      setError(msg(e));
    } finally {
      setBusy(false);
    }
  }

  const filteredLocal = useMemo(() => {
    const q = localFilter.trim().toLowerCase();
    if (!q) return localPorts;
    return localPorts.filter(
      (p) =>
        p.process.toLowerCase().includes(q) ||
        String(p.port).includes(q) ||
        p.protocol.toLowerCase().includes(q) ||
        p.address.toLowerCase().includes(q),
    );
  }, [localPorts, localFilter]);

  return (
    <Stack>
      <div className="flex flex-wrap gap-2">
        {(
          [
            ["dns", "DNS Lookup"],
            ["ping", "Ping & Latency"],
            ["traceroute", "Traceroute"],
            ["ports", "TCP / UDP Ports"],
            ["local", "Local Ports & PIDs"],
          ] as [NetTab, string][]
        ).map(([id, label]) => (
          <button
            key={id}
            type="button"
            onClick={() => setTab(id)}
            className={`rounded-field border px-3 py-1.5 text-xs font-medium ${
              tab === id ? "border-signal bg-signal/15 text-ink" : "border-edge bg-raised text-ink-soft"
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      <div className={`${cardCls} space-y-4`}>
        {tab !== "local" ? (
          <div className="flex flex-wrap items-end gap-3">
            <div className="min-w-[220px] flex-1">
              <label className="label block">Hostname or IP</label>
              <input value={host} onChange={(e) => setHost(e.target.value)} className={`${fieldCls} mt-1 font-mono`} placeholder="example.com" />
            </div>
            {tab === "ping" && (
              <div className="w-24">
                <label className="label block">Count</label>
                <input type="number" min={1} max={20} value={count} onChange={(e) => setCount(Number(e.target.value))} className={`${fieldCls} mt-1 font-mono`} />
              </div>
            )}
            {tab === "ports" && (
              <>
                <div className="min-w-[200px] flex-1">
                  <label className="label block">Ports (max 20)</label>
                  <input value={portsInput} onChange={(e) => setPortsInput(e.target.value)} className={`${fieldCls} mt-1 font-mono`} />
                </div>
                <div className="w-28">
                  <label className="label block">Protocol</label>
                  <select value={proto} onChange={(e) => setProto(e.target.value as "tcp" | "udp")} className={`${fieldCls} mt-1`}>
                    <option value="tcp">TCP</option>
                    <option value="udp">UDP</option>
                  </select>
                </div>
              </>
            )}
            <Button onClick={() => void runActive()}>{busy ? "Running…" : "Run"}</Button>
          </div>
        ) : (
          <div className="flex flex-wrap items-center gap-2">
            <input
              value={localFilter}
              onChange={(e) => setLocalFilter(e.target.value)}
              placeholder="Filter by port, protocol or process..."
              className={`${fieldCls} flex-1`}
            />
            <Button onClick={() => void runActive()}>{busy ? "Scanning…" : "Scan local ports"}</Button>
          </div>
        )}

        {error ? <Notice kind="error">{error}</Notice> : null}

        {tab === "dns" && dnsRes && (
          <div className="space-y-2">
            <div className="font-mono text-xs text-ink-soft">
              {dnsRes.host} · {dnsRes.latency_ms} ms · {dnsRes.records.length} records
            </div>
            <div className="divide-y divide-edge rounded-field border border-edge bg-raised">
              {dnsRes.records.map((r, i) => (
                <div key={i} className="flex gap-4 px-3 py-2 font-mono text-xs">
                  <span className="w-16 font-semibold text-ink">{r.type}</span>
                  <span className="break-all text-ink-soft">{r.value}</span>
                </div>
              ))}
            </div>
          </div>
        )}

        {tab === "ping" && pingRes && (
          <div className="space-y-3">
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-5">
              {[
                ["Avg RTT", `${pingRes.avg_ms} ms`],
                ["Min / Max", `${pingRes.min_ms} / ${pingRes.max_ms} ms`],
                ["Jitter", `${pingRes.jitter_ms} ms`],
                ["Packet Loss", `${pingRes.loss_pct}%`],
                ["DNS Lookup", `${pingRes.dns_lookup_ms} ms`],
              ].map(([k, v]) => (
                <div key={k} className="rounded-field border border-edge bg-raised p-2.5">
                  <div className="text-xs text-ink-faint">{k}</div>
                  <div className="font-mono text-sm font-semibold text-ink">{v}</div>
                </div>
              ))}
            </div>
            <pre className="max-h-56 overflow-auto rounded-field border border-edge bg-raised p-3 font-mono text-xs text-ink-soft">
              {pingRes.raw}
            </pre>
          </div>
        )}

        {tab === "traceroute" && traceRes && (
          <div className="space-y-2">
            <div className="overflow-x-auto rounded-field border border-edge">
              <table className="w-full text-left font-mono text-xs">
                <thead className="border-b border-edge bg-raised text-ink-soft">
                  <tr>
                    <th className="px-3 py-2">Hop</th>
                    <th className="px-3 py-2">IP</th>
                    <th className="px-3 py-2">RTTs</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-edge">
                  {traceRes.hops.map((h) => (
                    <tr key={h.hop}>
                      <td className="px-3 py-1.5">{h.hop}</td>
                      <td className="px-3 py-1.5">{h.ip}</td>
                      <td className="px-3 py-1.5 text-ink-soft">{h.rtts.join("  ")}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}

        {tab === "ports" && portRes.length > 0 && (
          <div className="divide-y divide-edge rounded-field border border-edge bg-raised">
            {portRes.map((p) => (
              <div key={`${p.protocol}-${p.port}`} className="flex items-center justify-between px-3 py-2 font-mono text-xs">
                <span>
                  {p.protocol.toUpperCase()} :{p.port}
                </span>
                <span className="font-semibold">{p.status}</span>
                <span className="text-ink-soft">{p.latency_ms} ms</span>
              </div>
            ))}
          </div>
        )}

        {tab === "local" && filteredLocal.length > 0 && (
          <div className="max-h-96 overflow-auto rounded-field border border-edge">
            <table className="w-full text-left font-mono text-xs">
              <thead className="border-b border-edge bg-raised text-ink-soft">
                <tr>
                  <th className="px-3 py-2">Proto</th>
                  <th className="px-3 py-2">Address</th>
                  <th className="px-3 py-2">Port</th>
                  <th className="px-3 py-2">State</th>
                  <th className="px-3 py-2">PID</th>
                  <th className="px-3 py-2">Process</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {filteredLocal.map((p, i) => (
                  <tr key={`${p.protocol}-${p.address}-${p.port}-${p.pid}-${i}`}>
                    <td className="px-3 py-1.5 font-semibold">{p.protocol}</td>
                    <td className="px-3 py-1.5">{p.address}</td>
                    <td className="px-3 py-1.5 font-semibold">{p.port}</td>
                    <td className="px-3 py-1.5">{p.state}</td>
                    <td className="px-3 py-1.5 text-ink-soft">{p.pid}</td>
                    <td className="px-3 py-1.5">{p.process}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </Stack>
  );
}

// ---------------------------------------------------------------------------
// 6. System Information (Local-only)
// ---------------------------------------------------------------------------

interface SysSnapshot {
  os: string;
  os_version: string;
  arch: string;
  go_version: string;
  hostname: string;
  uptime_seconds: number;
  cpu_model: string;
  cpu_cores: number;
  cpu_load_pct: number;
  ram_total_bytes: number;
  ram_used_bytes: number;
  ram_used_pct: number;
  disks: { mount: string; filesystem: string; total_bytes: number; used_bytes: number; used_pct: number }[];
  gpus: { name: string; vram_bytes: number; driver_version: string }[];
  network_interfaces: { name: string; up: boolean; mac: string; addresses: string[] }[];
}

function fmtGB(bytes: number): string {
  return `${(bytes / (1024 ** 3)).toFixed(1)} GB`;
}

export function SystemInfoTool(): React.ReactElement {
  const [info, setInfo] = useState<SysSnapshot | null>(null);
  const [markdown, setMarkdown] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [copied, setCopied] = useState("");

  const refresh = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const data = await request<{ info: SysSnapshot; markdown: string }>("/api/v1/suite/sysinfo");
      setInfo(data.info);
      setMarkdown(data.markdown);
    } catch (e) {
      setError(msg(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  return (
    <Stack>
      <div className="flex flex-wrap gap-2">
        <Button onClick={() => void refresh()}>{loading ? "Refreshing…" : "Refresh"}</Button>
        <Button
          onClick={() => {
            void navigator.clipboard.writeText(markdown);
            setCopied("Copied Markdown report.");
            window.setTimeout(() => setCopied(""), 2000);
          }}
        >
          Copy Markdown
        </Button>
        <Button
          onClick={() => {
            if (!info) return;
            void navigator.clipboard.writeText(JSON.stringify(info, null, 2));
            setCopied("Copied JSON report.");
            window.setTimeout(() => setCopied(""), 2000);
          }}
        >
          Copy JSON
        </Button>
        <Button onClick={() => window.print()}>Print</Button>
      </div>

      {error ? <Notice kind="error">{error}</Notice> : null}
      {copied ? <Notice kind="ok">{copied}</Notice> : null}

      {info && (
        <div className="grid gap-4 md:grid-cols-2">
          <div className={`${cardCls} space-y-2`}>
            <h3 className="text-sm font-semibold text-ink">OS & Host</h3>
            <dl className="space-y-1 text-xs">
              <div><dt className="inline text-ink-soft">OS: </dt><dd className="inline font-mono">{info.os_version}</dd></div>
              <div><dt className="inline text-ink-soft">Hostname: </dt><dd className="inline font-mono">{info.hostname}</dd></div>
              <div><dt className="inline text-ink-soft">Arch / Runtime: </dt><dd className="inline font-mono">{info.arch} · {info.go_version}</dd></div>
              <div><dt className="inline text-ink-soft">Uptime: </dt><dd className="inline font-mono">{Math.floor(info.uptime_seconds / 3600)}h {Math.floor((info.uptime_seconds % 3600) / 60)}m</dd></div>
            </dl>
          </div>

          <div className={`${cardCls} space-y-2`}>
            <h3 className="text-sm font-semibold text-ink">CPU, RAM & GPU</h3>
            <p className="text-xs text-ink">{info.cpu_model || "CPU"} ({info.cpu_cores} logical cores)</p>
            {info.ram_total_bytes > 0 && (
              <div>
                <div className="flex justify-between font-mono text-xs text-ink-soft">
                  <span>RAM: {fmtGB(info.ram_used_bytes)} / {fmtGB(info.ram_total_bytes)}</span>
                  <span>{info.ram_used_pct.toFixed(0)}%</span>
                </div>
                <div className="mt-1 h-2 overflow-hidden rounded-full bg-raised">
                  <div className="h-full bg-signal" style={{ width: `${Math.min(100, info.ram_used_pct)}%` }} />
                </div>
              </div>
            )}
            {info.gpus.map((g, i) => (
              <p key={i} className="font-mono text-xs text-ink-soft">
                GPU: {g.name} {g.driver_version ? `(driver ${g.driver_version})` : ""}
              </p>
            ))}
          </div>

          <div className={`${cardCls} space-y-2`}>
            <h3 className="text-sm font-semibold text-ink">Disks & Storage</h3>
            {info.disks.map((d) => (
              <div key={d.mount} className="space-y-1 text-xs">
                <div className="flex justify-between font-mono">
                  <span className="font-semibold">{d.mount} ({d.filesystem})</span>
                  <span className="text-ink-soft">{fmtGB(d.used_bytes)} / {fmtGB(d.total_bytes)}</span>
                </div>
                <div className="h-2 overflow-hidden rounded-full bg-raised">
                  <div className="h-full bg-signal" style={{ width: `${Math.min(100, d.used_pct)}%` }} />
                </div>
              </div>
            ))}
          </div>

          <div className={`${cardCls} space-y-2`}>
            <h3 className="text-sm font-semibold text-ink">Network Interfaces</h3>
            <div className="max-h-56 space-y-1.5 overflow-y-auto text-xs">
              {info.network_interfaces
                .filter((i) => i.addresses.length > 0)
                .map((i) => (
                  <div key={i.name} className="rounded border border-edge bg-raised p-2">
                    <div className="flex justify-between font-semibold">
                      <span>{i.name}</span>
                      <span>{i.up ? "UP" : "DOWN"}</span>
                    </div>
                    <div className="font-mono text-ink-soft">{i.addresses.join(" · ")}</div>
                  </div>
                ))}
            </div>
          </div>
        </div>
      )}
    </Stack>
  );
}

// ---------------------------------------------------------------------------
// 7. Regex Playground (JS RegExp + Go RE2)
// ---------------------------------------------------------------------------

const REGEX_PRESETS: { label: string; pattern: string; sample: string }[] = [
  { label: "Email", pattern: `(?<user>[a-z0-9._-]+)@(?<domain>[a-z0-9.-]+\\.[a-z]{2,})`, sample: "Contact alex@toolsusy.dev or support@doclip.app." },
  { label: "URL", pattern: `https?://[^\\s/$.?#].[^\\s]*`, sample: "Visit https://alexgalhardo.github.io/toolsusy/ and https://stuarty.com/" },
  { label: "IPv4", pattern: `\\b(?:\\d{1,3}\\.){3}\\d{1,3}\\b`, sample: "Servers: 192.168.1.42 and 1.1.1.1" },
  { label: "UUID v4", pattern: `[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}`, sample: "id=550e8400-e29b-41d4-a716-446655440000" },
  { label: "SemVer", pattern: `v?(?<major>\\d+)\\.(?<minor>\\d+)\\.(?<patch>\\d+)`, sample: "Releases: v0.13.0 and v0.20.0" },
  { label: "Hex Color", pattern: `#[0-9a-fA-F]{6}\\b`, sample: "Palette: #86abff, #58d391, #111215" },
];

export function RegexPlaygroundTool(): React.ReactElement {
  const [engine, setEngine] = useState<"js" | "re2">("js");
  const [pattern, setPattern] = useState(REGEX_PRESETS[0].pattern);
  const [flags, setFlags] = useState("gi");
  const [text, setText] = useState(REGEX_PRESETS[0].sample);
  const [replacement, setReplacement] = useState("$<user> [at] $<domain>");
  const [re2Result, setRe2Result] = useState<{
    match_count: number;
    elapsed_ms: number;
    matches: { full: string; start: number; end: number; groups: { index: number; name?: string; value: string }[] }[];
    replaced?: string;
  } | null>(null);
  const [re2Error, setRe2Error] = useState("");

  function toggleFlag(ch: string) {
    setFlags((prev) => (prev.includes(ch) ? prev.replace(ch, "") : prev + ch));
  }

  const jsEval = useMemo(() => {
    if (engine !== "js" || !pattern) return { error: "", matches: [], replaced: "" };
    try {
      const safeFlags = flags.replace(/[^gimsu]/g, "");
      const re = new RegExp(pattern, safeFlags);
      const list: { full: string; start: number; end: number; groups: { index: number; name?: string; value: string }[] }[] = [];
      if (safeFlags.includes("g")) {
        for (const m of text.matchAll(re)) {
          const idx = m.index ?? 0;
          const groups = m.map((val, gi) => ({ index: gi, value: val ?? "" }));
          list.push({ full: m[0], start: idx, end: idx + m[0].length, groups });
          if (list.length >= 200) break;
        }
      } else {
        const m = re.exec(text);
        if (m) {
          const groups = m.map((val, gi) => ({ index: gi, value: val ?? "" }));
          list.push({ full: m[0], start: m.index, end: m.index + m[0].length, groups });
        }
      }
      return { error: "", matches: list, replaced: text.replace(re, replacement) };
    } catch (e) {
      return { error: msg(e), matches: [], replaced: "" };
    }
  }, [engine, pattern, flags, text, replacement]);

  useEffect(() => {
    if (engine !== "re2") return;
    const t = window.setTimeout(async () => {
      setRe2Error("");
      try {
        const goPattern = pattern.replace(/\(\?<([A-Za-z_]\w*)>/g, "(?P<$1>");
        const goRepl = replacement.replace(/\$<([A-Za-z_]\w*)>/g, "${$1}");
        const data = await request<NonNullable<typeof re2Result>>("/api/v1/suite/regex", {
          method: "POST",
          body: JSON.stringify({ pattern: goPattern, text, flags, replacement: goRepl, do_replace: true }),
        });
        setRe2Result(data);
      } catch (e) {
        setRe2Error(msg(e));
        setRe2Result(null);
      }
    }, 200);
    return () => window.clearTimeout(t);
  }, [engine, pattern, flags, text, replacement]);

  const activeError = engine === "js" ? jsEval.error : re2Error;
  const activeMatches = engine === "js" ? jsEval.matches : (re2Result?.matches ?? []);
  const activeReplaced = engine === "js" ? jsEval.replaced : (re2Result?.replaced ?? "");

  return (
    <Stack>
      <div className={`${cardCls} space-y-3`}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex gap-1.5">
            {(["js", "re2"] as const).map((e) => (
              <button
                key={e}
                type="button"
                onClick={() => setEngine(e)}
                className={`rounded-field border px-3 py-1 text-xs font-medium ${
                  engine === e ? "border-signal bg-signal/15 text-ink" : "border-edge bg-raised text-ink-soft"
                }`}
              >
                {e === "js" ? "JavaScript RegExp" : "Go RE2 (Linear-time)"}
              </button>
            ))}
          </div>
          <div className="flex gap-1">
            {["g", "i", "m", "s", "u"].map((f) => (
              <button
                key={f}
                type="button"
                onClick={() => toggleFlag(f)}
                className={`rounded border px-2 py-1 font-mono text-xs ${
                  flags.includes(f) ? "border-signal bg-signal/20 font-bold text-ink" : "border-edge text-ink-soft"
                }`}
              >
                {f}
              </button>
            ))}
          </div>
        </div>

        <input
          value={pattern}
          onChange={(e) => setPattern(e.target.value)}
          placeholder="Regular expression..."
          className={`${fieldCls} font-mono`}
        />

        <div className="flex flex-wrap gap-1.5">
          {REGEX_PRESETS.map((p) => (
            <button
              key={p.label}
              type="button"
              onClick={() => {
                setPattern(p.pattern);
                setText(p.sample);
              }}
              className="rounded-full border border-edge bg-raised px-2.5 py-0.5 text-xs text-ink-soft hover:text-ink"
            >
              {p.label}
            </button>
          ))}
        </div>

        {activeError ? <Notice kind="error">{activeError}</Notice> : null}
      </div>

      <div className="grid gap-4 lg:grid-cols-[1.2fr_0.8fr]">
        <div className={`${cardCls} space-y-3`}>
          <label className="label block">Test string ({activeMatches.length} matches)</label>
          <textarea rows={6} value={text} onChange={(e) => setText(e.target.value)} className={`${fieldCls} font-mono`} />
          <label className="label block">Replacement pattern</label>
          <input value={replacement} onChange={(e) => setReplacement(e.target.value)} className={`${fieldCls} font-mono`} />
          <label className="label block">Replacement preview</label>
          <pre className="whitespace-pre-wrap rounded-field border border-edge bg-raised p-3 font-mono text-xs text-ink">
            {activeReplaced}
          </pre>
        </div>

        <div className={`${cardCls} space-y-2`}>
          <h3 className="text-sm font-semibold text-ink">Matches & Capture Groups</h3>
          <div className="max-h-80 space-y-2 overflow-y-auto">
            {activeMatches.length === 0 ? (
              <p className="text-xs text-ink-soft">No matches.</p>
            ) : (
              activeMatches.map((m, idx) => (
                <div key={idx} className="rounded-field border border-edge bg-raised p-2.5 font-mono text-xs">
                  <div className="font-semibold text-ink">
                    Match #{idx + 1} [{m.start}..{m.end}]: {m.full}
                  </div>
                  {m.groups.slice(1).map((g) => (
                    <div key={g.index} className="mt-0.5 text-ink-soft">
                      ${g.index}
                      {g.name ? ` (${g.name})` : ""}: {g.value}
                    </div>
                  ))}
                </div>
              ))
            )}
          </div>
        </div>
      </div>
    </Stack>
  );
}
