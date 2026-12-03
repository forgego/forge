---
sidebar_position: 10
title: Go REST API errors
sidebar_label: API Errors
description: API exceptions and error responses.
image: /social-card.png
---

# API Errors

The API layer splits exception types and RFC 7807 Problem Details mapping across two packages:

- `github.com/gosaz-dev/gosaz/api/exceptions` defines the API exception types (`*exceptions.APIException` and its concrete subtypes).
- `github.com/gosaz-dev/gosaz/api/errors` defines RFC 7807 `Problem`, `BaseError`, `ValidationError`, the error code registry, and `ErrorMapper`, which maps `*exceptions.*` values to `*errors.Problem` responses.

## Exception types (`api/exceptions`)

- `exceptions.AuthenticationFailed` (`401`)
- `exceptions.NotAuthenticated` (`401`)
- `exceptions.PermissionDenied` (`403`)
- `exceptions.Throttled` (`429`)
- `exceptions.NotFound` (`404`)
- `exceptions.MethodNotAllowed` (`405`)
- `exceptions.ParseError` (`400`)
- `exceptions.NotAcceptable` (`406`)
- `exceptions.UnsupportedMediaType` (`415`)
- `exceptions.ValidationError` (`400`, with field-level `Errors map[string][]string`)

`api/errors` also provides `errors.ValidationError` (constructed with `errors.NewValidationError(message)`, `errors.NewFieldValidationError`, or `errors.NewMultipleFieldValidationError`) for building RFC 7807 field validation problems directly.

## Error codes (`api/errors`)

Error codes are registered in `api/errors` (`ErrorCodeRegistry`) and can be documented via the error registry.

## Next steps

- [Validation & Errors](/docs/validation-errors/)
- [OpenAPI](/docs/api/openapi/)
