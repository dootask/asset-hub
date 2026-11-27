import type { Metadata } from "next";
import "./globals.css";
import { ThemeProvider } from "@/components/providers/theme-provider";
import { ThemeInitScript } from "@/components/providers/ThemeInitScript";
import { FeedbackProvider } from "@/components/providers/feedback-provider";
import { Toaster } from "@/components/ui/sonner";

export const metadata: Metadata = {
  title: "Asset Hub 资产管理插件",
  description:
    "Asset Hub 是 DooTask 的资产管理插件，提供资产全生命周期管理能力。",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  const themeStorageKey = "asset_hub_theme";
  return (
    <html lang="en" suppressHydrationWarning>
      <body
        suppressHydrationWarning
        className="antialiased"
      >
        <ThemeInitScript storageKey={themeStorageKey} />
        <ThemeProvider
          attribute="class"
          defaultTheme="system"
          storageKey={themeStorageKey}
          enableSystem
          disableTransitionOnChange
        >
          <FeedbackProvider>
            {children}
            <Toaster position="top-center" />
          </FeedbackProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
