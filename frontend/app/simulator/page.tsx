"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import Shell from "@/components/Shell";
import { api, getToken } from "@/lib/api";
import { useEffect } from "react";

export default function SimulatorPage() {
  const router = useRouter();
  const [count, setCount] = useState(5);
  const [fault, setFault] = useState("");
  const [result, setResult] = useState<any>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!getToken()) router.replace("/");
  }, [router]);

  async function run() {
    setBusy(true);
    setError("");
    try {
      const body: any = { count };
      if (fault) body.fault = fault;
      const res = await api("/api/simulator/generate", {
        method: "POST",
        body: JSON.stringify(body),
      });
      setResult(res);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Shell>
      <div className="panel">
        <h2>Trip simulator</h2>
        <p className="muted">Creates synthetic Addis Ababa trips with optional faults, then runs the checks.</p>
        <div className="row">
          <div className="field">
            <label>Count</label>
            <input type="number" min={1} max={50} value={count} onChange={(e) => setCount(Number(e.target.value))} />
          </div>
          <div className="field">
            <label>Fault</label>
            <select value={fault} onChange={(e) => setFault(e.target.value)}>
              <option value="">Mixed</option>
              <option value="none">None</option>
              <option value="gps_jump">GPS jump</option>
              <option value="detour">Detour</option>
              <option value="wrong_fare">Wrong fare</option>
              <option value="long_trip">Long trip</option>
              <option value="lost_gps">Lost GPS</option>
            </select>
          </div>
          <button className="btn" disabled={busy} onClick={run}>{busy ? "Running..." : "Generate"}</button>
        </div>
        {error && <div className="error">{error}</div>}
        {result && (
          <div style={{ marginTop: 12 }}>
            <p>Created {result.generated?.created} trips · opened {result.cases_opened} cases</p>
            <div className="mono">{JSON.stringify(result.generated?.faults || [], null, 2)}</div>
            <button className="btn secondary" style={{ marginTop: 10 }} onClick={() => router.push("/cases")}>Go to inbox</button>
          </div>
        )}
      </div>
    </Shell>
  );
}
