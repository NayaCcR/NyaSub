import type { Metadata, Viewport } from "next";
import "./globals.css";
import { ShellGate } from "@/components/layout/shell-gate";
import { AuthProvider } from "@/components/providers/auth-provider";
import { LocaleProvider } from "@/components/providers/locale-provider";
import { ThemeProvider } from "@/components/providers/theme-provider";
import { siteConfig } from "@/lib/site-config";

export const metadata: Metadata = {
  title: { default: siteConfig.branding.appName, template: `%s · ${siteConfig.branding.appName}` },
  applicationName: siteConfig.branding.appName,
  icons: {
    icon: siteConfig.branding.faviconUrl,
    shortcut: siteConfig.branding.faviconUrl,
    apple: siteConfig.branding.logoUrl,
  },
};

export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#f3f8fb" },
    { media: "(prefers-color-scheme: dark)", color: "#0f141b" },
  ],
  width: "device-width",
  initialScale: 1,
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="zh" suppressHydrationWarning>
      <head>
        {/* Apply the theme before paint so it does not flash. */}
        <script
          dangerouslySetInnerHTML={{
            __html: `(()=>{try{const v=localStorage.getItem('nya.theme')||'system';const m=window.matchMedia('(prefers-color-scheme: dark)').matches;document.documentElement.classList.toggle('dark',v==='dark'||(v==='system'&&m));}catch(e){}})()`,
          }}
        />
      </head>
      <body className="min-h-screen bg-background text-foreground antialiased">
        <ThemeProvider>
          <LocaleProvider>
            <AuthProvider>
              <ShellGate>{children}</ShellGate>
            </AuthProvider>
          </LocaleProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
