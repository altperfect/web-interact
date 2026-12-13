# Webhook Console

Self-hosted capture service for HTTP callbacks and DNS lookups. Each webhook gets a readable name; HTTP requests sent to `<slug>.<DNS_ZONE>` (or `/at/<slug>` when no DNS zone is set) are stored with method, path, query string, headers, body and client IP, and every DNS query for that name is stored with its type, source address and the answer that was returned. The console shows both feeds in one list, and a webhook answers with its own HTTP response and its own DNS records. Guest access can be enabled per webhook with a share link.

![main page](screenshots/main.jpg)

## Quick Start

1. Create an env file:

   ```sh
   cp .env.example .env
   openssl rand -hex 32
   ```

   Put the random value in `APP_SECRET`, set a strong `POSTGRES_PASSWORD`, and set `PUBLIC_BASE_URL` to your console subdomain. Leave `DNS_ZONE` and `DNSOOB_SECRET` empty for HTTP-only capture; set both to turn DNS capture on.

2. Build and run:

   ```sh
   make build && make deploy
   ```

3. Open `http://localhost:8080` for local testing, or your `PUBLIC_BASE_URL` behind nginx.

DNS capture needs one more piece: the companion resolver `dnsoob` serves the zone named in `DNS_ZONE` on port 53, pulls its answer rules from the console, and posts each query back to it. `DNSOOB_SECRET` must hold the same value on the console and the resolver, because it signs that ingest call.

## Features

- Creation of multiple webhook names, with optional custom names.
- HTTP capture of method, path, query string, headers, body, and client IP.
- DNS capture on `<slug>.<DNS_ZONE>`: every query type is recorded with its name, type, source IP, and answer. `A`, `AAAA`, `CNAME`, `TXT`, and `NS` come from the webhook's own rule; other types get `NOERROR` with no records, so clients fall through to the address query.
- Request body viewers for raw text, formatted JSON/XML/HTML, images, and multipart data.
- One search over captured requests, DNS queries, and notes.
- Per-request notes and copyable request details.
- HTTP response settings: status code, body, content type, headers, and redirects.
- DNS response settings: record type, values, TTL (1–86400 seconds, default 60), and strategy — all values, round-robin, or rebind. Rebind alternates addresses and answers the capture address first.
- Response view showing what was actually sent back to the client.
- Per-webhook guest share links.
- New-request indicators, optional sound alerts, and Telegram notifications that carry the source organisation and its location.
- Configurable retention window and request body limit.

## Nginx

Use [configs/nginx/webhook-site.conf](configs/nginx/webhook-site.conf) as a starting point. The sample serves the console host and one capture host. The important pieces are:

- Your console host proxies to the app container port.
- `example.com/webhook/<data>` redirects to `https://<console host>/<data>`.
- For DNS capture, add a server block of your own on top of the sample: `server_name *.<DNS_ZONE>` proxying to the app, with a native-capture location that passes the requested host through. The certificate covers exactly one label, so `a.b.<DNS_ZONE>` cannot work over TLS.
- Forwarded headers are set so the app can build HTTPS links and record the original client IP.

If your root domain already has a server block, copy only the two `/webhook` locations into that existing block.
