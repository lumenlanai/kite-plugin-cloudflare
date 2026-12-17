# Cloudflare for Kite

[简体中文](README.zh-CN.md)

Manage Cloudflare zones, DNS records, HTTPS settings, Authenticated Origin Pulls and origin certificates from Kite. The plugin also reads account usage costs.

## Connect a Cloudflare account

In Kite, install the Cloudflare plugin and provide a Cloudflare API token in the `token` field. Limit the token to the accounts and zones you want to manage.

| Capability | Token permissions |
| --- | --- |
| List zones and DNS records | Zone Read and DNS Read |
| Create, update, or delete a DNS record | DNS Edit |
| Read account usage costs | Billing Read |
| Read or change HTTPS and origin pull settings | Zone Settings Read or Edit, as appropriate |
| Read or manage origin certificates | SSL and Certificates permissions for the relevant zones |

Certificate issuance takes a public certificate signing request and a matching list of hostnames.

## Icon

Kite displays the first letter of the plugin name. The 1.0.0 package omits a logo because the project's offline release preparation could not verify Cloudflare's brand terms for third-party integrations.
