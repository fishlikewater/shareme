[English](discovery-and-pairing.md) | [Chinese](discovery-and-pairing.zh-CN.md)

# Discovery and pairing

This document explains how devices on the LAN discover each other, are added manually, and complete pairing.

## Automatic discovery

- Each active IPv4 interface sends UDP announcements to its subnet-directed broadcast address and also to `255.255.255.255`.
- The default discovery port is `19091` (`SHAREME_DISCOVERY_UDP_PORT`), with an announcement interval of about `2s`; the actual interval has ±20% jitter (configurable via `SHAREME_DISCOVERY_INTERVAL`).
- After an interface address changes, announcements are replayed immediately to the new target without restarting the app.
- `SHAREME_DISCOVERY_BROADCAST_ADDR` explicitly specifies the broadcast target, for multi-interface or special network environments.
- `SHAREME_DISCOVERY_LISTEN_ADDR` controls the listen address, defaulting to `:19091`.

## macOS local network permission

Since macOS 15, UDP broadcasts and LAN connections are gated by Local Network privacy; the first use requires allowing the prompt, and without authorization discovery and pairing fail silently. See [runtime data and troubleshooting](runtime-and-troubleshooting.md#macos-local-network-permission) for how to investigate.

## Manual add

When broadcast is unreachable, enter `IP[:port]` in the device list to add a device. The desktop app first requests `/peer/identity` from the peer to verify the protocol version and identity; after verification the device is registered as reachable, with the port defaulting to `19090`.

## Pairing

- The pairing short code is derived from both parties' nonces and both device fingerprints, and is valid for 2 minutes.
- Inbound pairing requests are only confirmed after explicit acceptance; they can be rejected and re-initiated.
- When both sides initiate pairing simultaneously, they converge on the smaller DeviceID to avoid double-pairing conflicts.

## Protocol version

The current peer protocol version is `2`. It does not interoperate with older versions; received announcements from older versions are marked incompatible.

## LAN REST

The desktop app process provides an HTTPS REST API (default `:52400`) authenticated with a Bearer token and device TLS certificates; for endpoints, error codes, and usage examples, see [LAN REST API](lan-api.md).
