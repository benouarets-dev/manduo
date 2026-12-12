import type { NextConfig } from "next"

const nextConfig: NextConfig = {
  devIndicators: false,
  ...(process.env.OPNGW_DEV_PORT && {
    distDir: `.next/opngw-${process.env.OPNGW_DEV_PORT}`,
    typescript: { tsconfigPath: `tsconfig.opngw-${process.env.OPNGW_DEV_PORT}.json` },
    async rewrites() {
      return {
        beforeFiles: [
          {
            source: "/:path((?!api/|_next/|file/|healthz$|favicon\\.ico$|manduo_[a-z_]+\\.png$).*)",
            has: [{ type: "host" as const, value: "(?<slug>[a-z0-9][a-z0-9-]*)\\.localhost" }],
            destination: "/portal/:slug/:path",
          },
        ],
        afterFiles: [],
        fallback: [],
      }
    },
  }),
  // Eigenständiger Server für das Container-Image (Dockerfile).
  output: "standalone",
  logging: { incomingRequests: { ignore: [/^\/(auth|datei)\//] } },
  productionBrowserSourceMaps: false,
  // Der Dev-Server lauscht auf allen Schnittstellen; Seiten über private Adressen (WLAN, Ethernet,
  // Hotspot, VPN/CGNAT) dürfen Dev-Assets und HMR laden.
  allowedDevOrigins: ["*.localhost", "10.*.*.*", "172.*.*.*", "192.168.*.*", "100.*.*.*"],
  // Dateien bis 25 MB gehen über Server Actions.
  // Persistenten Turbopack-Disk-Cache abschalten, damit .next nicht auf mehrere GB anwächst.
  experimental: {
    serverActions: { bodySizeLimit: "27mb" },
    proxyClientMaxBodySize: "27mb",
    turbopackFileSystemCacheForDev: false,
    turbopackFileSystemCacheForBuild: false,
  },
  // Im Entwicklungsmodus heißen Stylesheets immer gleich, Safari behält sie über Neustarts.
  // Mit der Kennung bekommt jeder Serverstart eigene Adressen.
  // Sicherheits-Header für alle Seiten außer den Dateien auf dem Download-Origin: kein Einbetten
  // in fremde Seiten (Clickjacking), kein MIME-Sniffing, Referrer nur als Origin, HTTPS erzwingen.
  // Bewusst keine Content-Security-Policy hier: Sie würde die Sandbox-CSP überschreiben, die
  // Datei-Antworten (z. B. SVG-Logos) aus der API mitbringen.
  async headers() {
    return [
      {
        source: "/((?!file/).*)",
        headers: [
          { key: "X-Frame-Options", value: "SAMEORIGIN" },
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          {
            key: "Strict-Transport-Security",
            value: "max-age=63072000; includeSubDomains",
          },
          {
            key: "Permissions-Policy",
            value: "camera=(), microphone=(), geolocation=(), payment=(self)",
          },
        ],
      },
    ]
  },
  deploymentId:
    process.env.NODE_ENV === "development" ? `dev-${Date.now()}` : undefined,
}

export default nextConfig
