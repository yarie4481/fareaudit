"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Shell from "@/components/Shell";
import { api, getToken } from "@/lib/api";

export default function PolicyPage() {
  const router = useRouter();
  const [rules, setRules] = useState<any[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!getToken()) {
      router.replace("/");
      return;
    }
    api("/api/policy")
      .then((r) => setRules(r.rules || []))
      .catch((e) => setError(e.message));
  }, [router]);

  return (
    <Shell>
      <div className="panel">
        <h2>Policy rules</h2>
        {error && <div className="error">{error}</div>}
        <table>
          <thead><tr><th>Code</th><th>Title</th><th>Rule</th></tr></thead>
          <tbody>
            {rules.map((r) => (
              <tr key={r.id}>
                <td><b>{r.code}</b></td>
                <td>{r.title}</td>
                <td>{r.body}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Shell>
  );
}
