---
page_title: "Authentication: creating Zoho OAuth credentials"
subcategory: "Guides"
description: |-
  How to obtain a client ID, client secret and refresh token for the StatusIQ provider.
---

# Authentication

The StatusIQ API uses [Zoho OAuth 2.0](https://www.zoho.com/accounts/protocol/oauth.html). For automation such as OpenTofu, use a **Self Client** and a **refresh token**. The refresh token does not expire, and the provider exchanges it for a new access token (valid for one hour) whenever needed.

## 1. Create a Self Client

1. Open the Zoho API Console for your data center, e.g. <https://api-console.zoho.com> (`.eu`, `.in`, `.com.au` or `.com.cn` for the other data centers).
2. Click **Get Started** (or **Add Client**) → **Self Client** → **Create Now**.
3. Write down the **Client ID** and **Client Secret**.

## 2. Generate a grant token

In the Self Client, open the **Generate Code** tab and enter:

* **Scope**: `StatusPages.Admin.All,StatusPages.Operations.All`
* **Time Duration**: up to 10 minutes
* **Description**: e.g. `OpenTofu`

Click **Create** and copy the generated code (the *grant token*).

-> `statusiq_site24x7_import` also needs `Site24x7.Admin.Read` to read your Site24x7 monitors: use `StatusPages.Admin.All,StatusPages.Operations.All,Site24x7.Admin.Read`. A Zoho token only gets the scopes you list, so if you add one later, generate a new refresh token.

-> The other resources need only the `StatusPages.Admin.*` scopes. Adding `StatusPages.Operations.All` now means the same credentials will keep working for incident and maintenance management in future releases.

## 3. Exchange the grant token for a refresh token

Before the grant token expires, run:

```shell
curl -X POST https://accounts.zoho.com/oauth/v2/token \
  -d "client_id=$CLIENT_ID" \
  -d "client_secret=$CLIENT_SECRET" \
  -d "code=$GRANT_TOKEN" \
  -d "grant_type=authorization_code"
```

The response contains a `refresh_token`. Store it in your secret manager.

~> Zoho allows at most 20 refresh tokens per user. When a 21st is created, the oldest is revoked, even if it is still in use. Share a single refresh token across pipelines rather than generating one per run.

## 4. Configure the provider

```shell
export STATUSIQ_DATA_CENTER=eu            # us, eu, in, au or cn
export STATUSIQ_CLIENT_ID=1000.XXXXXXXX
export STATUSIQ_CLIENT_SECRET=xxxxxxxx
export STATUSIQ_REFRESH_TOKEN=1000.xxxx.xxxx
tofu plan
```

### CI/CD (GitHub Actions)

```yaml
- uses: opentofu/setup-opentofu@v1
- run: tofu init && tofu plan
  env:
    STATUSIQ_DATA_CENTER: us
    STATUSIQ_CLIENT_ID: ${{ secrets.STATUSIQ_CLIENT_ID }}
    STATUSIQ_CLIENT_SECRET: ${{ secrets.STATUSIQ_CLIENT_SECRET }}
    STATUSIQ_REFRESH_TOKEN: ${{ secrets.STATUSIQ_REFRESH_TOKEN }}
```

## Using a static access token

For a quick one-off run, you can pass an access token directly with `access_token` / `STATUSIQ_ACCESS_TOKEN`. Access tokens expire after one hour and are not refreshed.

## Revoking a refresh token

```shell
curl -X POST "https://accounts.zoho.com/oauth/v2/token/revoke?token=$REFRESH_TOKEN"
```
