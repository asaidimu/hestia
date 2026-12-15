# Auth API

## session

### Authenticate and receive a session token

**`POST`** `/system/auth/session/create`

Authenticate and receive a session token

- **Handler:** `system:auth:session:create`
- **Bootstrap-safe:** Yes

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7bf7-9a1c-e9a90b646c72": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d801-7009-b420-f2541b60257e"
      },
      "type": "object"
    }
  },
  "name": "LoginInput",
  "schemas": {
    "019fba9e-d801-7009-b420-f2541b60257e": {
      "fields": {
        "019fba9e-d801-742a-aa22-9eae14a8a757": {
          "name": "email",
          "type": "string"
        },
        "019fba9e-d802-7c02-916f-466de5a94aa2": {
          "name": "password",
          "type": "string"
        }
      },
      "name": "payload"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7690-8b45-a4b7a47233bb": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-73d9-baff-9a0b72332142"
      },
      "type": "object"
    }
  },
  "name": "LoginOutput",
  "schemas": {
    "019fba9e-d801-73d9-baff-9a0b72332142": {
      "fields": {
        "019fba9e-d801-74c8-bced-1708c3336ac9": {
          "name": "token",
          "type": "string"
        },
        "019fba9e-d802-75c9-908b-bc56305de4e8": {
          "name": "user",
          "type": "record"
        },
        "019fba9e-d803-7500-b780-9c40f28a99b3": {
          "name": "expires_at",
          "type": "integer"
        }
      },
      "name": "LoginDocumentView"
    }
  },
  "version": "1.0.0"
}
```

---

### Get the current session's user and expiry

**`GET`** `/system/auth/session/get`

Get the current session's user and expiry

- **Handler:** `system:auth:session:get`
- **Bootstrap-safe:** Yes

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7580-aac1-0f30111d423a": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7198-9fd2-6a162bdae5b7"
      },
      "type": "object"
    }
  },
  "name": "SessionOutput",
  "schemas": {
    "019fba9e-d801-7198-9fd2-6a162bdae5b7": {
      "fields": {
        "019fba9e-d801-7b77-a669-f6eaf657508a": {
          "name": "user",
          "type": "record"
        },
        "019fba9e-d802-7736-a6cb-f63192f5f3cc": {
          "name": "expires_at",
          "type": "integer"
        }
      },
      "name": "SessionDocumentView"
    }
  },
  "version": "1.0.0"
}
```

---

### Logout

**`DELETE`** `/system/auth/session/delete`

Logout

- **Handler:** `system:auth:session:delete`
- **Bootstrap-safe:** Yes

#### Request Body

```json
{
  "name": "DeleteSessionInput",
  "version": "1.0.0"
}
```

---

### List the current user's active sessions

**`GET`** `/system/auth/session/list`

List the current user's active sessions

- **Handler:** `system:auth:session:list`
- **Bootstrap-safe:** Yes

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7b7a-a88d-51cd6394c162": {
      "name": "sessions",
      "schema": {
        "id": "019fba9e-d801-7f26-b0d4-7984134e61a4"
      },
      "type": "array"
    }
  },
  "name": "SessionListDocumentView",
  "schemas": {
    "019fba9e-d801-7f26-b0d4-7984134e61a4": {
      "fields": {
        "019fba9e-d801-7985-b3ce-494a18e98c41": {
          "name": "session_id",
          "type": "string"
        },
        "019fba9e-d802-731b-a325-444c0e44426c": {
          "name": "issued_at",
          "type": "integer"
        },
        "019fba9e-d803-79ec-828a-279ef2cee8eb": {
          "name": "expires_at",
          "type": "integer"
        },
        "019fba9e-d804-7d5b-a0c9-bb94a91aad27": {
          "name": "last_seen_at",
          "type": "integer"
        },
        "019fba9e-d805-7678-a663-37a26a1f08ad": {
          "name": "ip",
          "type": "string"
        },
        "019fba9e-d806-775e-9f9e-3c0c90154f77": {
          "name": "user_agent",
          "type": "string"
        },
        "019fba9e-d807-7dd5-ab60-0410bd41eab1": {
          "name": "device_label",
          "type": "string"
        },
        "019fba9e-d808-7563-aa1c-439896e0c99c": {
          "name": "current",
          "type": "boolean"
        }
      },
      "name": "SessionSummary"
    }
  },
  "version": "1.0.0"
}
```

---

### Revoke a specific session by ID

**`DELETE`** `/system/auth/session/revoke`

Revoke a specific session by ID

- **Handler:** `system:auth:session:revoke`
- **Bootstrap-safe:** Yes

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-77a7-a51b-571bc215901a": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d801-7445-835c-80dcfa1c0b80"
      },
      "type": "object"
    }
  },
  "name": "RevokeSessionInput",
  "schemas": {
    "019fba9e-d801-7445-835c-80dcfa1c0b80": {
      "fields": {
        "019fba9e-d801-7189-a341-16dc80880d6f": {
          "name": "session_id",
          "type": "string"
        }
      },
      "name": "payload"
    }
  },
  "version": "1.0.0"
}
```

---

### Revoke all sessions except the current one

**`DELETE`** `/system/auth/session/revoke_others`

Revoke all sessions except the current one

- **Handler:** `system:auth:session:revoke_others`
- **Bootstrap-safe:** Yes

---

### Validate a session token

**`GET`** `/system/auth/session/validate`

Validate a session token

- **Handler:** `system:auth:session:validate`
- **Internal:** Yes

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7b3c-b57d-0bfc4f9f5bb3": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-78a5-8751-64b8f2a798b4"
      },
      "type": "object"
    }
  },
  "name": "ClaimsOutput",
  "schemas": {
    "019fba9e-d801-78a5-8751-64b8f2a798b4": {
      "fields": {
        "019fba9e-d801-7320-a1e4-616a8909a2bc": {
          "name": "user_id",
          "type": "string"
        },
        "019fba9e-d802-7857-afae-f5819fb8065d": {
          "name": "session_id",
          "type": "string"
        },
        "019fba9e-d803-71f5-8ee3-84991c15c7f4": {
          "name": "issued_at",
          "type": "integer"
        },
        "019fba9e-d804-7b98-a336-d737f6384128": {
          "name": "expires_at",
          "type": "integer"
        },
        "019fba9e-d805-73ca-a2ae-043f56cd8693": {
          "name": "created_at",
          "type": "integer"
        }
      },
      "name": "ClaimsDocumentView"
    }
  },
  "version": "1.0.0"
}
```

---

## password

### Request password reset email

**`POST`** `/system/auth/password/reset`

Request password reset email

- **Handler:** `system:auth:password:reset`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7cd7-b6dd-e37cfaa9cbf0": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d801-7c6e-b098-fc9fc528d3e5"
      },
      "type": "object"
    }
  },
  "name": "PasswordResetInput",
  "schemas": {
    "019fba9e-d801-7c6e-b098-fc9fc528d3e5": {
      "fields": {
        "019fba9e-d801-7f06-9456-d4e978faa8c4": {
          "name": "email",
          "type": "string"
        }
      },
      "name": "payload"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7964-9bd0-efb69976b17a": {
      "name": "message",
      "type": "string"
    }
  },
  "name": "MessageOutput",
  "version": "1.0.0"
}
```

---

### Confirm password reset with token

**`PATCH`** `/system/auth/password/confirm`

Confirm password reset with token

- **Handler:** `system:auth:password:confirm`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7ccc-af47-be09f07bad1b": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d801-7995-9bbe-8a5c989361ba"
      },
      "type": "object"
    }
  },
  "name": "PasswordConfirmInput",
  "schemas": {
    "019fba9e-d801-7995-9bbe-8a5c989361ba": {
      "fields": {
        "019fba9e-d801-73f1-980b-c0ac7a149151": {
          "name": "token",
          "type": "string"
        },
        "019fba9e-d802-7086-b787-8d2b3a837a16": {
          "name": "password",
          "type": "string"
        }
      },
      "name": "payload"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7964-9bd0-efb69976b17a": {
      "name": "message",
      "type": "string"
    }
  },
  "name": "MessageOutput",
  "version": "1.0.0"
}
```

---

## apikey

### Validate an API key

**`GET`** `/system/auth/apikey/validate`

Validate an API key

- **Handler:** `system:auth:apikey:validate`
- **Internal:** Yes

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7b3c-b57d-0bfc4f9f5bb3": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-78a5-8751-64b8f2a798b4"
      },
      "type": "object"
    }
  },
  "name": "ClaimsOutput",
  "schemas": {
    "019fba9e-d801-78a5-8751-64b8f2a798b4": {
      "fields": {
        "019fba9e-d801-7320-a1e4-616a8909a2bc": {
          "name": "user_id",
          "type": "string"
        },
        "019fba9e-d802-7857-afae-f5819fb8065d": {
          "name": "session_id",
          "type": "string"
        },
        "019fba9e-d803-71f5-8ee3-84991c15c7f4": {
          "name": "issued_at",
          "type": "integer"
        },
        "019fba9e-d804-7b98-a336-d737f6384128": {
          "name": "expires_at",
          "type": "integer"
        },
        "019fba9e-d805-73ca-a2ae-043f56cd8693": {
          "name": "created_at",
          "type": "integer"
        }
      },
      "name": "ClaimsDocumentView"
    }
  },
  "version": "1.0.0"
}
```

---

## bootstrap

### Set bootstrap admin password

**`PATCH`** `/system/auth/bootstrap/password/set`

Set bootstrap admin password

- **Handler:** `system:auth:bootstrap:password:set`
- **Bootstrap-safe:** Yes

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7672-85bb-b063c752a73c": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d801-73ca-951e-96f8524f4adc"
      },
      "type": "object"
    }
  },
  "name": "BootstrapPasswordInput",
  "schemas": {
    "019fba9e-d801-73ca-951e-96f8524f4adc": {
      "fields": {
        "019fba9e-d801-7571-b010-1c62ae1f7911": {
          "name": "email",
          "type": "string"
        },
        "019fba9e-d802-7c13-b2f2-4d07719ac7b0": {
          "name": "password",
          "type": "string"
        }
      },
      "name": "payload"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7964-9bd0-efb69976b17a": {
      "name": "message",
      "type": "string"
    }
  },
  "name": "MessageOutput",
  "version": "1.0.0"
}
```

---

## token

### Issue an ephemeral API key for privilege elevation

**`POST`** `/system/auth/token/elevate`

Issue an ephemeral API key for privilege elevation

- **Handler:** `system:auth:token:elevate`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-742c-93cc-08566623c2d9": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d801-7789-9aa0-4ebe9ec52b19"
      },
      "type": "object"
    }
  },
  "name": "ElevateInput",
  "schemas": {
    "019fba9e-d801-7789-9aa0-4ebe9ec52b19": {
      "fields": {
        "019fba9e-d801-78fa-97c2-8c1ea8ef30d6": {
          "name": "email",
          "type": "string"
        },
        "019fba9e-d802-745e-933c-f0b6429844dc": {
          "name": "password",
          "type": "string"
        }
      },
      "name": "payload"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-73bf-bd53-719e16f456d2": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7cc5-a0fd-3e12628c9092"
      },
      "type": "object"
    }
  },
  "name": "ElevateOutput",
  "schemas": {
    "019fba9e-d801-7cc5-a0fd-3e12628c9092": {
      "fields": {
        "019fba9e-d801-7dde-94ea-b05b341b1402": {
          "name": "key",
          "type": "string"
        }
      },
      "name": "ElevateDocumentView"
    }
  },
  "version": "1.0.0"
}
```

---

### Prune expired token blocklist entries

**`POST`** `/system/auth/token/blocklist/prune`

Prune expired token blocklist entries

- **Handler:** `system:auth:token:blocklist:prune`
- **Internal:** Yes

---
