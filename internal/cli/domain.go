package cli

// NpmID is Nginx Proxy Manager's app.
const NpmID = "nginx-proxy-manager"

// AdguardID is AdGuard Home's app.
const AdguardID = "adguard-home"

// TunnelService is where the tunnel sends public traffic: the proxy, so
// CrowdSec sees and blocks it like LAN traffic.
const TunnelService = "http://" + NpmID + ":80"

// CloudflarePermissions is what CLOUDFLARE_API_TOKEN needs.
const CloudflarePermissions = "Zone › Zone › Read, Zone › DNS › Edit, and Account › Cloudflare Tunnel › Edit"

// CloudflareAPI is the Cloudflare API base URL (tests point it at a fake).
var CloudflareAPI = "https://api.cloudflare.com/client/v4"
