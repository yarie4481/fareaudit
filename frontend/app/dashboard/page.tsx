"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Shell from "@/components/Shell";
import { api, getToken } from "@/lib/api";

export default function DashboardPage() {
  const router = useRouter();
  const [stats, setStats] = useState<any>(null);
  const [cases, setCases] = useState<any[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!getToken()) {
      router.replace("/");
      return;
    }
    Promise.all([
      api("/api/stats"),
      api("/api/cases"),
    ]).then(([s, c]) => {
      setStats(s);
      setCases((c.cases || []).slice(0, 8));
    }).catch((e) => setError(e.message));
  }, [router]);

  const birr = (s: number) => ((s || 0) / 100).toFixed(2);

  return (
    <Shell>
      <div className="grid">
        <div className="card"><h3>Trips checked</h3><div className="value">{stats?.trips_checked ?? "—"}</div></div>
        <div className="card"><h3>Trips flagged</h3><div className="value">{stats?.trips_flagged ?? "—"}</div></div>
        <div className="card"><h3>Open cases</h3><div className="value">{stats?.cases_open ?? "—"}</div></div>
        <div className="card"><h3>Overcharge (ETB)</h3><div className="value">{stats ? birr(stats.overcharge_santim) : "—"}</div></div>
      </div>

      <div className="panel">
        <h2>Recent cases</h2>
        {error && <div className="error">{error}</div>}
        <table>
          <thead>
            <tr><th>ID</th><th>Source</th><th>Status</th><th>Cause</th><th>Overcharge</th></tr>
          </thead>
          <tbody>
            {cases.map((c) => (
              <tr key={c.id} style={{ cursor: "pointer" }} onClick={() => router.push(`/cases/${c.id}`)}>
                <td>#{c.id}</td>
                <td>{c.source}</td>
                <td><span className={`badge ${c.status}`}>{c.status}</span></td>
                <td>{c.cause || "—"}</td>
                <td>{birr(c.overcharge_santim)} ETB</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Shell>
  );
}
