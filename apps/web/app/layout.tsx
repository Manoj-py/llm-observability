import "./globals.css";
import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "LLM Observability Chat",
  description: "Multi-turn chatbot with an inference logging pipeline",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
