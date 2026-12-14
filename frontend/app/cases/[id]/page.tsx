"use client";

import dynamic from "next/dynamic";
import { useEffect, useMemo, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import Shell from "@/components/Shell";
import { ApiError, api, clearToken, getRole, getToken } from "@/lib/api";

const TripMap = dynamic(() => import("@/components/TripMap"), { ssr: false });

export default function CaseDetailPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [data, setData] = useState<any>(null);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState("");
  const [busy, setBusy] = useState(false);
  const [rejectReason, setRejectReason] = useState("");
  const [showReject, setShowReject] = useState(false);
  const [role, setRole] = useState("operator");

  async function load() {
    const res = await api(`/api/cases/${id}`);
    setData(res);
    return res;
  }

  function handleAuthError(e: any) {
    if (e instanceof ApiError && e.status === 401) {
      clearToken();
      router.replace("/");
      return true;
    }
    const msg = String(e?.message || "");
    if (msg.toLowerCase().includes("invalid token") || msg.toLowerCase().includes("missing token")) {
      clearToken();
      router.replace("/");
      return true;
    }
    return false;
  }

  useEffect(() => {
    setRole(getRole() || "operator");
    if (!getToken()) {
      router.replace("/");
      return;
    }
    load().catch((e) => {
      if (!handleAuthError(e)) setError(e.message || "Failed to load case");
    });
  }, [id, router]);

  const trace = useMemo(() => {
    const raw = data?.case?.trip?.gps_trace;
    if (!raw) return [];
    try {
      const pts = typeof raw === "string" ? JSON.parse(raw) : raw;
      return (pts || []).map((p: any) => ({ lat: p.lat, lng: p.lng }));
    } catch {
      return [];
    }
  }, [data]);

  function flashFeedback(message: string, kind: "ok" | "err" = "ok") {
    if (kind === "ok") {
      setError("");
      setSuccess(message);
    } else {
      setSuccess("");
      setError(message);
    }
    // Keep banner in view — users were missing feedback below the fold / after reload.
    requestAnimationFrame(() => {
      const el = document.getElementById("case-feedback");
      el?.scrollIntoView({ behavior: "smooth", block: "nearest" });
    });
  }

  async function approve() {
    setError("");
    setSuccess("");
    setBusy(true);
    try {
      const res = await api(`/api/cases/${id}/approve`, { method: "POST", body: "{}" });
      // Show feedback immediately — case reload can be slow and used to leave UI stuck on Working...
      setData((prev: any) =>
        prev
          ? {
              ...prev,
              case: { ...prev.case, status: "closed", closed_at: new Date().toISOString() },
              actions: (prev.actions || []).map((a: any) =>
                a.status === "proposed" ? { ...a, status: "executed" } : a
              ),
            }
          : prev
      );
      flashFeedback(`Approved. ${res.actions_executed || 0} action(s) executed. Case is now closed.`);
      setBusy(false);
      try {
        await load();
      } catch (e: any) {
        if (!handleAuthError(e)) {
          /* keep success; status may refresh on next visit */
        }
      }
    } catch (e: any) {
      if (!handleAuthError(e)) flashFeedback(e.message || "Approve failed", "err");
      setBusy(false);
    }
  }

  async function reject() {
    setError("");
    setSuccess("");
    setBusy(true);
    try {
      await api(`/api/cases/${id}/reject`, {
        method: "POST",
        body: JSON.stringify({ reason: rejectReason || "Rejected by operator" }),
      });
      setShowReject(false);
      setData((prev: any) =>
        prev
          ? {
              ...prev,
              case: { ...prev.case, status: "rejected", closed_at: new Date().toISOString() },
              actions: (prev.actions || []).map((a: any) =>
                a.status === "proposed" ? { ...a, status: "rejected" } : a
              ),
            }
          : prev
      );
      flashFeedback("Rejected. Case is now closed.");
      setBusy(false);
      try {
        await load();
      } catch (e: any) {
        if (!handleAuthError(e)) {
          /* keep success */
        }
      }
    } catch (e: any) {
      if (!handleAuthError(e)) flashFeedback(e.message || "Reject failed", "err");
      setBusy(false);
    }
  }

  if (!data) {
    return (
      <Shell>
        <div className="panel">
          {error ? (
            <>
              <div className="error">{error}</div>
              <p className="muted" style={{ marginTop: 10 }}>
                If you see invalid token, please Logout and sign in again.
              </p>
              <button className="btn" style={{ marginTop: 10 }} onClick={() => { clearToken(); router.push("/"); }}>
                Go to login
              </button>
            </>
          ) : (
            "Loading case..."
          )}
        </div>
      </Shell>
    );
  }

  const c = data.case;
  const trip = c.trip || {};
  const canDecide = c.status === "pending_approval";
  const needsSupervisor = c.autonomy_required === "supervisor";
  const roleBlocked = needsSupervisor && role !== "supervisor";
  const buttonsDisabled = busy || !canDecide || roleBlocked;

  return (
    <Shell>
      <div className="panel">
        <div className="row" style={{ justifyContent: "space-between" }}>
          <div>
            <h2 style={{ margin: 0 }}>Case #{c.id}</h2>
            <div className="muted">
              {c.source} · <span className={`badge ${c.status}`}>{c.status}</span> · {c.autonomy_required} · signed in as <b>{role}</b>
            </div>
          </div>
          <div className="row">
            <button className="btn" disabled={buttonsDisabled} onClick={approve}>
              {busy ? "Working..." : "Approve"}
            </button>
            <button
              className="btn danger"
              disabled={busy || !canDecide || roleBlocked}
              onClick={() => { setShowReject(true); setSuccess(""); setError(""); }}
            >
              Reject
            </button>
          </div>
        </div>

        {(success || error) && (
          <div id="case-feedback" className={success ? "success" : "error"} role="status" aria-live="polite" style={{ marginTop: 12 }}>
            {success || error}
          </div>
        )}

        {!canDecide && (
          <p className="muted" style={{ marginTop: 10 }}>
            This case is <b>{c.status}</b>, so Approve/Reject are disabled.
          </p>
        )}
        {canDecide && roleBlocked && (
          <p className="error" style={{ marginTop: 10 }}>
            This case needs a <b>supervisor</b>.
            Log out and sign in as <b>supervisor@fareaudit.local / supervisor123</b>.
          </p>
        )}

        {showReject && canDecide && !roleBlocked && (
          <div style={{ marginTop: 12 }}>
            <div className="field">
              <label>Reject reason</label>
              <input
                value={rejectReason}
                onChange={(e) => setRejectReason(e.target.value)}
                placeholder="Why are you rejecting?"
              />
            </div>
            <div className="row">
              <button className="btn danger" disabled={busy} onClick={reject}>
                {busy ? "Working..." : "Confirm reject"}
              </button>
              <button className="btn secondary" disabled={busy} onClick={() => setShowReject(false)}>Cancel</button>
            </div>
          </div>
        )}
      </div>

      <div className="split">
        <div className="panel">
          <h2>Map</h2>
          {trip.pickup_lat ? (
            <TripMap
              pickup={{ lat: trip.pickup_lat, lng: trip.pickup_lng }}
              dropoff={{ lat: trip.dropoff_lat, lng: trip.dropoff_lng }}
              trace={trace}
            />
          ) : (
            <p className="muted">No trip coordinates</p>
          )}
          <p className="muted" style={{ marginTop: 10 }}>
            Recorded {trip.recorded_distance_m} m / {trip.recorded_duration_s}s · Charged {((trip.charged_fare_santim || 0) / 100).toFixed(2)} ETB
          </p>
        </div>
        <div className="panel">
          <h2>Decision</h2>
          <p><b>Cause:</b> {c.cause || "—"}</p>
          <p><b>Policy:</b> {c.policy_rule_code || "—"}</p>
          <p><b>Confidence:</b> {c.confidence || "—"}</p>
          <p><b>Overcharge:</b> {((c.overcharge_santim || 0) / 100).toFixed(2)} ETB</p>
          <p>{c.explanation}</p>
          <h2 style={{ marginTop: 16 }}>Actions</h2>
          <ul>
            {(data.actions || []).map((a: any) => (
              <li key={a.id}>{a.type} · {((a.amount_santim || 0) / 100).toFixed(2)} ETB · <b>{a.status}</b></li>
            ))}
          </ul>
        </div>
      </div>

      <div className="split">
        <div className="panel">
          <h2>Agent steps</h2>
          <div className="steps">
            {(data.steps || []).length === 0 && <p className="muted">No tool steps yet.</p>}
            {(data.steps || []).map((s: any) => (
              <div key={s.id} style={{ marginBottom: 10 }}>
                <b>{s.tool_name}</b> <span className="muted">#{s.step_index} · {s.duration_ms}ms</span>
                <div className="mono">{JSON.stringify(s.output_json || {}, null, 2).slice(0, 400)}</div>
              </div>
            ))}
          </div>
        </div>
        <div className="panel">
          <h2>Messages</h2>
          {(data.messages || []).map((m: any) => (
            <div key={m.id} style={{ marginBottom: 8 }}>
              <b>{m.sender}</b>
              <div>{m.body}</div>
            </div>
          ))}
        </div>
      </div>
    </Shell>
  );
}
