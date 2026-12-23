# Cloudflare for Kite

[简体中文](README.zh-CN.md)

Manage Cloudflare zones, DNS records, HTTPS settings, Authenticated Origin Pulls and origin certificates from Kite. The plugin also reads account usage costs.

## Connect a Cloudflare account

In Kite, install the Cloudflare plugin and enter a Cloudflare **user** API token
(account API tokens don't work). "View the guide" on that page opens the token
form with the permissions already filled in. Grant all of them at once:

| Permission | Used for |
| --- | --- |
| Zone Read | Listing zones |
| DNS Edit | Reading and changing DNS records |
| Zone Settings Edit | HTTPS and origin pull settings |
| SSL and Certificates Edit | Edge and origin certificates |
| Billing Read | Account usage costs |

The plugin never receives your token: Kite adds it to each request.

Certificate issuance takes a public certificate signing request and a matching list of hostnames.

## Icon

Kite displays the first letter of the plugin name. The 1.0.0 package omits a logo because the project's offline release preparation could not verify Cloudflare's brand terms for third-party integrations.
