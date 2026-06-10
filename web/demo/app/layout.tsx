import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "edigo demo",
  description: "Demo site rendered from edigo via @edigo/sdk-react",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
