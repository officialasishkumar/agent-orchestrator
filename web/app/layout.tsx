import "./globals.css";
import type { Metadata } from "next";
import ToastProvider from "./components/ToastProvider";

export const metadata: Metadata = {
  title: "Worktree Control Panel",
  description: "Pick repos from GitHub, spin up isolated worktree workspaces, launch Claude or Codex in tmux."
};

export default function RootLayout({
  children
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en">
      <body>
        <ToastProvider>{children}</ToastProvider>
      </body>
    </html>
  );
}
