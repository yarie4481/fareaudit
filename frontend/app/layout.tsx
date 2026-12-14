import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "FareAudit",
  description: "AI trip dispute and fare audit analyst",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body suppressHydrationWarning>{children}</body>
    </html>
  );
}
