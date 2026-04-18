import "./globals.css";
import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Worktree Control Panel",
  description: "Manage feature worktrees, tmux sessions, and session launch state via API"
};

export default function RootLayout({
  children
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
