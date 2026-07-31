package middleware

import (
	"net"
	"strings"

	"github.com/gofiber/fiber/v3"
)

// clientIPKey is where the resolved address is stashed for the request.
const clientIPKey = "shdev.client_ip"

// cfConnectingIP is Cloudflare's client-address header.
const cfConnectingIP = "CF-Connecting-IP"

// ResolveClientIP determines the client address once per request and stores it.
//
// This exists because fiber.Config.ProxyHeader is a trap. Fiber's Ctx.IP() reads:
//
//	if IsProxyTrusted() && config.ProxyHeader != "" {
//	    return extractIPFromHeader(config.ProxyHeader)   // "" when absent
//	}
//	return fasthttp.RemoteIP()
//
// There is no fallback. Setting ProxyHeader to "CF-Connecting-IP" therefore makes
// c.IP() return the EMPTY STRING for every request that does not carry that header —
// which is every local request, every request through nginx without Cloudflare, and
// every request that reaches the origin directly.
//
// That is not a cosmetic problem. An empty IP means the rate limiter has nothing to
// bucket on, so per-IP limiting silently stops working — verified here: 25 requests
// logged `ip=""` and seven consecutive contact submissions passed a limit of five.
// The analytics visitor hash would collapse every visitor into one bucket for the
// same reason.
//
// So the precedence chain is explicit instead, and always terminates at the socket
// address, which cannot be spoofed and cannot be absent.
func ResolveClientIP(trustProxy bool) fiber.Handler {
	return func(c fiber.Ctx) error {
		c.Locals(clientIPKey, resolveIP(c, trustProxy))
		return c.Next()
	}
}

// ClientIP returns the address resolved by ResolveClientIP.
//
// Falls back to resolving on the spot if the middleware did not run — a handler
// reached in a test, for instance. Returning "" here would silently disable whatever
// abuse control called it, so it never does.
func ClientIP(c fiber.Ctx) string {
	if v, ok := c.Locals(clientIPKey).(string); ok && v != "" {
		return v
	}
	return resolveIP(c, false)
}

// resolveIP walks the precedence chain.
//
// Forwarded headers are consulted ONLY when trustProxy is set. Trusting them while
// directly exposed lets any client set its own address, which defeats every per-IP
// control at once — and does so invisibly, because the logs then show whatever the
// attacker chose.
func resolveIP(c fiber.Ctx, trustProxy bool) string {
	if trustProxy {
		// Cloudflare first. CF overwrites this header on every request rather than
		// appending to it, so a client cannot prepend a forged value the way it can
		// with X-Forwarded-For.
		if ip := firstValidIP(c.Get(cfConnectingIP)); ip != "" {
			return ip
		}

		// Then X-Forwarded-For, LEFTMOST entry. The header is a chain appended to by
		// each hop, so the original client is on the left and the proxies are on the
		// right. Reading the rightmost value would return the address of our own
		// nginx for every request.
		//
		// The leftmost entry is client-supplied and therefore forgeable, which is
		// exactly why this branch is gated on trustProxy: nginx is configured to
		// overwrite rather than append, so behind our own proxy the leftmost value
		// is the one nginx observed.
		if ip := firstValidIP(c.Get(fiber.HeaderXForwardedFor)); ip != "" {
			return ip
		}
	}

	// The socket peer. Always present, never forgeable.
	if ip := c.RequestCtx().RemoteIP(); ip != nil {
		return ip.String()
	}
	return ""
}

// firstValidIP returns the first parseable address from a comma-separated list.
//
// Validation matters: an unvalidated value becomes a Redis key and a log field, so a
// header of `a,b,c,…` repeated would otherwise create unbounded distinct rate-limit
// buckets — each one trivially bypassable.
func firstValidIP(header string) string {
	if header == "" {
		return ""
	}
	for _, part := range strings.Split(header, ",") {
		candidate := strings.TrimSpace(part)
		if candidate == "" {
			continue
		}
		// Strip a port if one was included: some proxies write `1.2.3.4:5678`.
		if host, _, err := net.SplitHostPort(candidate); err == nil {
			candidate = host
		}
		if net.ParseIP(candidate) != nil {
			return candidate
		}
	}
	return ""
}
