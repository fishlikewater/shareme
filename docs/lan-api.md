[English](lan-api.md) | [Chinese](lan-api.zh-CN.md)

# LAN REST API

At startup the desktop app additionally provides an HTTPS REST API for trusted clients on the LAN. The API shares the same runtime services as the desktop UI and does not duplicate business logic.

## Toggle and configuration

| Environment variable | Default | Description |
| --- | --- | --- |
| `SHAREME_API_ENABLED` | `true` | Whether to start the REST listener; when `false` the process does not listen on that port |
| `SHAREME_API_LISTEN_ADDR` | `:52400` | Listen address; invalid values fall back to the default; port `0` means a random port (for tests) |
| `SHAREME_API_TOKEN` | Empty | Bearer token override; when unset, `<data dir>/api-token` is read or generated |

When `SHAREME_API_TOKEN` is unset, the first start generates a 32-byte random token (hex-encoded, permissions `0600`) in the data directory, and later starts reuse the same file. To change it: delete the `api-token` file and restart, or set the environment variable directly.

## Transport and authentication

- HTTPS only (TLS 1.3), reusing the same device certificates as peer-to-peer transfer; the server requires clients to present any certificate (no chain validation).
- Except for the health check, all endpoints require the `Authorization: Bearer <token>` header.
- Authentication failures always return `401 {"error":"unauthorized"}` without leaking details.

Example:

```bash
curl --cert client.crt --key client.key --cacert server.crt \
  -H "Authorization: Bearer $SHAREME_API_TOKEN" \
  https://192.168.1.10:52400/v1/bootstrap
```

## Endpoints

All paths are prefixed with `/v1`; response bodies are JSON.

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| GET | `/v1/health` | No | Liveness check, returns `{"status":"ok"}` |
| GET | `/v1/bootstrap` | Yes | Full startup snapshot (local identity, devices, pairings, conversations, messages, transfers) |
| GET | `/v1/identity` | Yes | Local identity (device ID, name, fingerprint, protocol version, TCP port) |
| POST | `/v1/pairings` | Yes | Initiate pairing, request body `{"peerDeviceId":"..."}` |
| POST | `/v1/pairings/:pairingID/confirm` | Yes | Confirm an initiated pairing, no request body |
| POST | `/v1/peers` | Yes | Add a device by address, request body `{"address":"192.168.1.20:19090"}` |
| POST | `/v1/peers/:peerDeviceID/messages` | Yes | Send a text message, request body `{"body":"..."}` |
| GET | `/v1/conversations/:conversationID/messages?before=<cursor>` | Yes | Paginated conversation history; an empty `before` returns the newest page |
| DELETE | `/v1/messages/:messageID` | Yes | Delete a message; returns `204` with no body on success |

## Error responses

On failure the response body is always `{"error":"<code>"}`; internal error details are only written to server logs.

| HTTP status | code | Trigger |
| --- | --- | --- |
| 400 | `invalid_request` | Request body is not valid JSON or a required field is empty |
| 401 | `unauthorized` | Missing or incorrect Bearer token |
| 404 | `not_found` | Pairing does not exist, has expired, was rejected, or was superseded by the other side |
| 502 | `peer_unavailable` | Failed to reach the peer device (network unreachable, peer refused, etc.) |
| 500 | `internal_error` | Local storage or other unclassified errors |

## Behavior notes

- Write operations are fully equivalent to the desktop UI: pairing and messages publish events, and the desktop receives updates in real time.
- A successful `POST /v1/peers` adds the device to the discovery list; messages require pairing first (the peer must be trusted).
- The API does not provide file upload or sending files by server-local path, to avoid exposing the server's file system.
