---
sidebar_position: 4
title: Go REST API authentication
sidebar_label: Authentication
description: Authentication classes and defaults.
image: /social-card.png
---

# Authentication

Authentication classes include token, session, JWT, basic, and API key auth.

## Set defaults

```go
api.SetDefaultAuthentication(
    authentication.NewTokenAuthentication(tokenResolver),
)
```

## Built-in auth classes

- TokenAuthentication
- SessionAuthentication
- JWTAuthentication
- BasicAuthentication
- APIKeyAuthentication

## Next steps

- [Permissions](/docs/api/permissions/)
- [Throttling](/docs/api/throttling/)
