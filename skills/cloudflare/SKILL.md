---
name: cloudflare
description: Operate Cloudflare from Kite - account, usage costs, zones, DNS records, HTTPS settings, origin pulls and origin certificates. Read this before changing a record or a site setting, or issuing or revoking a certificate.
---

# Cloudflare in Kite

Tools appear with the `cloudflare_` prefix, for example `cloudflare_list_resources`. The short names below leave it out; call each tool by the full name shown in your current tool list. Use only the tools you can see: a Kite setup may keep some of them for its own screens. If a tool named here is missing, say so and let the user do that step in Kite or in the Cloudflare dashboard.

## Read first

- `get_account` checks that the token is active and returns an account name.
- `get_billing` returns this month's usage cost, last month's and a forecast. `accountId` is optional; without it you get the account of the first zone. A `status` of `unsupported` means there is no zone to take an account from.
- `list_resources` lists zones and DNS records. `kind` is `""` (both, the default), `domain` or `dns_record`. When the reply has `next`, pass it back as `cursor` with the same `kind`. One page of records covers one zone, so keep paging before you say something does not exist. A `status` of `partial` means the records could not be read; `code` says why.
- `list_dns_records` lists the records of one zone (`zoneId`, then `cursor` from `next`).
- `get_dns_record` reads one record (`zoneId`, `recordId`).
- `get_zone_settings` reads a zone's HTTPS and origin authentication settings (`zoneId`).
- `list_origin_certificates` lists a zone's origin certificates (`zoneId`, then `cursor`).

A `zoneId` is the `id` of a `domain` row. The `id` of a `dns_record` row is `zoneId/recordId`. No tool here adds or removes a zone.

## Confirmations

Reading runs directly. `set_ssl_mode`, `set_origin_pull`, `issue_origin_certificate`, `delete_dns_record` and `revoke_origin_certificate` are held for the user's decision: the reply says `needs_confirmation` and carries a `callId`. Tell the user what will change, then wait. Check the result with `kite_get_ops_call` and that `callId`. Do not send the same call again while it is waiting, and never report it as done before the result says so.

`create_dns_record`, `update_dns_record` and `set_always_use_https` follow the write setting of this connection and may run at once. Read the current state and agree on the change with the user first.

The user's settings for this connection can require more confirmations or turn actions off. Do not try another route around a refusal.

## DNS records

- **Before creating**, look through `list_resources` or `list_dns_records` for the same name and type, so you do not add a duplicate.
- `create_dns_record` needs `zoneId`, `name`, `type` and `content`; `ttl` and `proxied` are optional. The reply is the new record, and `created` carries its `zoneId/recordId`.
- `update_dns_record` needs `zoneId` and `recordId`; send only the fields that change (`name`, `type`, `content`, `ttl`, `proxied`).
- **Before deleting**, read the record and confirm it is the right one. `delete_dns_record` takes either `zoneId` with `recordId`, or the `id` from `list_resources`. Never both.

## HTTPS, origin pulls and origin certificates

- `get_zone_settings` returns `ssl`, `always_use_https`, `tls_client_auth` and the edge certificate packs.
- `set_ssl_mode` accepts `full` or `strict` only. `set_always_use_https` and `set_origin_pull` take `zoneId` and `enabled`. All three read the setting back after writing it.
- `set_origin_pull` switches Global Authenticated Origin Pulls. The client certificate is shared across Cloudflare: it shows that a request comes from the Cloudflare network, not from this zone. The origin still needs a hostname allowlist. Set up the origin to accept the certificate before requiring it.
- `issue_origin_certificate` takes `zoneId`, `csr`, `hostnames` and `validityDays`:
  - `csr` is a public PEM certificate signing request with an RSA or ECDSA key. **The private key stays on the origin server.** Never ask for it and never accept it in the chat.
  - The DNS names in the request must be exactly the `hostnames` (at most 200), all inside the zone. IP, email and URI names are refused.
  - `validityDays` is one of `7`, `30`, `90`, `365`, `730`, `1095` or `5475`.
  - The reply carries the public certificate and its `id`; `created` carries the same ID.
- `revoke_origin_certificate` takes `certId` and **cannot be undone**. Use `list_origin_certificates` only to check which certificate it is; it does not show where a certificate is installed. Before revoking, check separately which certificate each origin server actually serves, or have a user who knows the deployment confirm that every origin has switched. If neither is possible, do not revoke.

## When something fails

| Code | What to do |
| --- | --- |
| `credential_rejected` | The user updates the API token in Kite. Never ask for the token in the chat. |
| `ops_permission_denied` | The token lacks a permission; point to the connection guide. |
| `ops_readback_mismatch` | The setting did not take. Read it with `get_zone_settings` and report what it is now. |
| `ops_preview_stale` | The record changed or is gone. Read again and ask again. |
| `not_found` | The record to delete does not exist. List the records again. |
| `mcp_input_invalid` | Check the arguments against the tool's schema and the rules above. |
| `ops_upstream_rejected` | Cloudflare refused the request or its reply could not be used. Read the current state before trying again. |
| `ops_outcome_unknown` | The action may or may not have happened. See below. |

**After `ops_outcome_unknown`, never just retry**: a second create can give a second record or certificate. Read with `list_resources`, `get_zone_settings` or `list_origin_certificates` first, report what you find, then decide with the user.
