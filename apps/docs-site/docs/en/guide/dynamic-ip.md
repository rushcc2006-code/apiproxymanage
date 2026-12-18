# Dynamic IP Discovery & Failover Guide

> **Rule**: Never hardcode business node IPs. Assigned IPs are only valid within `ttlSeconds` (default 60–300s).

1. Call `GET https://dispatch.<domain>/v1/endpoints?token=<API_TOKEN>&service=ecommerce`.
2. Cache `endpoints[]` and `routeToken`, then send HTTPS requests to `https://<ip>:<port>` with standard TLS verification enabled.
3. On connect/TLS timeout or `502/503/504`, fail over to the next backup endpoint; refresh discovery with exponential backoff if all endpoints fail.
