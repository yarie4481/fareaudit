"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Shell from "@/components/Shell";
import { api, getToken } from "@/lib/api";

export default function CasesPage() {
  const router = useRouter();
  const [cases, setCases] = useState<any[]>([]);
  const [status, setStatus] = useState("pending_approval");
  const [error, setError] = useState("");

  useEffect(() => {
    if (!getToken()) {
      router.replace("/");
      return;
    }
    const q = status ? `?status=${status}` : "";
    api(`/api/cases${q}`)
      .then((r) => setCases(r.cases || []))
      .catch((e) => setError(e.message));
  }, [router, status]);

  return (
    <Shell>
      <div className="panel">
        <div className="row" style={{ justifyContent: "space-between", alignItems: "center" }}>
          <h2 style={{ margin: 0 }}>Inbox</h2>
          <select value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="pending_approval">Pending approval</option>
            <option value="open">Open</option>
            <option value="investigating">Investigating</option>
            <option value="closed">Closed</option>
            <option value="">All</option>
          </select>
        </div>
        {error && <div className="error">{error}</div>}
        <table>
          <thead>
            <tr><th>ID</th><th>Trip</th><th>Status</th><th>Autonomy</th><th>Overcharge</th><th></th></tr>
          </thead>
          <tbody>
            {cases.map((c) => (
              <tr key={c.id}>
                <td>#{c.id}</td>
                <td>{c.trip?.external_id || "—"}</td>
                <td><span className={`badge ${c.status}`}>{c.status}</span></td>
                <td>{c.autonomy_required}</td>
                <td>{((c.overcharge_santim || 0) / 100).toFixed(2)} ETB</td>
                <td><button className="btn secondary" onClick={() => router.push(`/cases/${c.id}`)}>Open</button></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Shell>
  );
}
