"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { clearToken } from "@/lib/api";

export default function Shell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const item = (href: string, label: string) => (
    <Link href={href} className={pathname === href ? "active" : ""}>{label}</Link>
  );

  return (
    <div className="shell">
      <div className="topbar">
        <div className="brand">Fare<span>Audit</span></div>
        <div className="nav">
          {item("/dashboard", "Dashboard")}
          {item("/cases", "Inbox")}
          {item("/policy", "Policy")}
          {item("/simulator", "Simulator")}
          <button onClick={() => { clearToken(); router.push("/"); }}>Logout</button>
        </div>
      </div>
      {children}
    </div>
  );
}
