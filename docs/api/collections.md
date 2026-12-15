# Collections API

## collection

### List collections

**`GET`** `/system/collections/collection/list`

List collections

- **Handler:** `system:collections:collection:list`

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7e4b-9bf1-d471f3d3333d": {
      "name": "page",
      "schema": {
        "id": "019fba9e-d801-77ce-bf6f-bee9f7ae1479"
      },
      "type": "object"
    }
  },
  "name": "CollectionListOutput",
  "schemas": {
    "019fba9e-d801-77ce-bf6f-bee9f7ae1479": {
      "fields": {
        "019fba9e-d801-776c-8058-4d23c1c31ecd": {
          "name": "collections",
          "schema": {
            "type": "string"
          },
          "type": "array"
        }
      },
      "name": "CollectionPage"
    }
  },
  "version": "1.0.0"
}
```

---

### Get collection

**`GET`** `/system/collections/collection/get/{name}`

Get collection

- **Handler:** `system:collections:collection:get`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7679-9188-f81421c40622": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-79dc-a528-b8cdd1d15cc7"
      },
      "type": "object"
    }
  },
  "name": "CollectionGetInput",
  "schemas": {
    "019fba9e-d801-79dc-a528-b8cdd1d15cc7": {
      "fields": {
        "019fba9e-d801-7b6c-a31f-2845dee14566": {
          "name": "name",
          "type": "string"
        }
      },
      "name": "arguments"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-76a1-a911-327e2532aaef": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-792b-8bb7-41c97556838a"
      },
      "type": "object"
    }
  },
  "name": "CollectionOutput",
  "schemas": {
    "019fba9e-d801-792b-8bb7-41c97556838a": {
      "fields": {
        "019fba9e-d801-7376-9f8d-3f728db56397": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-701a-aa4d-1383f0bd1722": {
          "name": "schema",
          "type": "record"
        },
        "019fba9e-d803-716d-b2a2-9b66b2bc6bd7": {
          "name": "created",
          "type": "string"
        },
        "019fba9e-d804-7b48-bfbb-bf92979109f2": {
          "name": "updated",
          "type": "string"
        }
      },
      "name": "CollectionMetaView"
    }
  },
  "version": "1.0.0"
}
```

---

### Create collection via API

**`POST`** `/system/collections/collection/create`

Create collection via API

- **Handler:** `system:collections:collection:create`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7be8-b825-733ce1c13b76": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "CollectionCreateInput",
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-76a1-a911-327e2532aaef": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-792b-8bb7-41c97556838a"
      },
      "type": "object"
    }
  },
  "name": "CollectionOutput",
  "schemas": {
    "019fba9e-d801-792b-8bb7-41c97556838a": {
      "fields": {
        "019fba9e-d801-7376-9f8d-3f728db56397": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-701a-aa4d-1383f0bd1722": {
          "name": "schema",
          "type": "record"
        },
        "019fba9e-d803-716d-b2a2-9b66b2bc6bd7": {
          "name": "created",
          "type": "string"
        },
        "019fba9e-d804-7b48-bfbb-bf92979109f2": {
          "name": "updated",
          "type": "string"
        }
      },
      "name": "CollectionMetaView"
    }
  },
  "version": "1.0.0"
}
```

---

### Delete collection via API

**`DELETE`** `/system/collections/collection/delete/{name}`

Delete collection via API

- **Handler:** `system:collections:collection:delete`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7e50-aa46-62be30cbd467": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-704d-be8f-63185845ea55"
      },
      "type": "object"
    }
  },
  "name": "CollectionDeleteInput",
  "schemas": {
    "019fba9e-d801-704d-be8f-63185845ea55": {
      "fields": {
        "019fba9e-d801-756b-88f5-d11d2f5f5df6": {
          "name": "name",
          "type": "string"
        }
      },
      "name": "arguments"
    }
  },
  "version": "1.0.0"
}
```

---

## document

### Query collection documents

**`POST`** `/system/collections/document/query/{name}`

Query collection documents

- **Handler:** `system:collections:document:query`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7733-9156-ebec24584f51": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-75f5-b9c8-61be4012cf07"
      },
      "type": "object"
    },
    "019fba9e-d802-7a50-904f-23c34ef44a1e": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "CollectionDocQueryInput",
  "schemas": {
    "019fba9e-d801-75f5-b9c8-61be4012cf07": {
      "fields": {
        "019fba9e-d801-7b6a-a934-31fe2b8a6e51": {
          "name": "name",
          "type": "string"
        }
      },
      "name": "arguments"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-74c1-9021-d829fb686a87": {
      "name": "page",
      "type": "record"
    }
  },
  "name": "CollectionQueryOutput",
  "version": "1.0.0"
}
```

---

### Create document in collection

**`POST`** `/system/collections/document/create/{name}`

Create document in collection

- **Handler:** `system:collections:document:create`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7f74-98da-ed5633b9b4b7": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7895-b706-a21ce9efa9bb"
      },
      "type": "object"
    },
    "019fba9e-d802-7358-84b4-197d61db121c": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "CollectionDocCreateInput",
  "schemas": {
    "019fba9e-d801-7895-b706-a21ce9efa9bb": {
      "fields": {
        "019fba9e-d801-7492-b411-14f902425c67": {
          "name": "name",
          "type": "string"
        }
      },
      "name": "arguments"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-756e-b974-7e7d15228344": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-73d4-b7f0-032eade8ac49"
      },
      "type": "object"
    }
  },
  "name": "CollectionDocumentOutput",
  "schemas": {
    "019fba9e-d801-73d4-b7f0-032eade8ac49": {
      "fields": {
        "019fba9e-d801-75bd-b2f1-254450194929": {
          "name": "id",
          "type": "string"
        },
        "019fba9e-d802-7b6e-87cc-f0e14d480753": {
          "name": "data",
          "type": "record"
        }
      },
      "name": "CollectionDocumentView"
    }
  },
  "version": "1.0.0"
}
```

---

### Get document from collection

**`GET`** `/system/collections/document/get/{name}/{doc_id}`

Get document from collection

- **Handler:** `system:collections:document:get`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-70b0-a567-4f765bc2f23d": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-73f1-9e84-51805ed7c37e"
      },
      "type": "object"
    }
  },
  "name": "CollectionDocGetInput",
  "schemas": {
    "019fba9e-d801-73f1-9e84-51805ed7c37e": {
      "fields": {
        "019fba9e-d801-719b-8550-92eb11a72cdd": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-7eb1-b317-a8b926951337": {
          "name": "doc_id",
          "type": "string"
        }
      },
      "name": "arguments"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-756e-b974-7e7d15228344": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-73d4-b7f0-032eade8ac49"
      },
      "type": "object"
    }
  },
  "name": "CollectionDocumentOutput",
  "schemas": {
    "019fba9e-d801-73d4-b7f0-032eade8ac49": {
      "fields": {
        "019fba9e-d801-75bd-b2f1-254450194929": {
          "name": "id",
          "type": "string"
        },
        "019fba9e-d802-7b6e-87cc-f0e14d480753": {
          "name": "data",
          "type": "record"
        }
      },
      "name": "CollectionDocumentView"
    }
  },
  "version": "1.0.0"
}
```

---

### Update document in collection

**`PATCH`** `/system/collections/document/update/{name}/{doc_id}`

Update document in collection

- **Handler:** `system:collections:document:update`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7b2b-9427-a92dcbf5eae9": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7145-9b46-e8125be71430"
      },
      "type": "object"
    },
    "019fba9e-d802-7799-ae10-05b150504439": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "CollectionDocUpdateInput",
  "schemas": {
    "019fba9e-d801-7145-9b46-e8125be71430": {
      "fields": {
        "019fba9e-d801-7d24-ba34-2e5254754415": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-7b36-a9fa-4678721cfbbb": {
          "name": "doc_id",
          "type": "string"
        }
      },
      "name": "arguments"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-756e-b974-7e7d15228344": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-73d4-b7f0-032eade8ac49"
      },
      "type": "object"
    }
  },
  "name": "CollectionDocumentOutput",
  "schemas": {
    "019fba9e-d801-73d4-b7f0-032eade8ac49": {
      "fields": {
        "019fba9e-d801-75bd-b2f1-254450194929": {
          "name": "id",
          "type": "string"
        },
        "019fba9e-d802-7b6e-87cc-f0e14d480753": {
          "name": "data",
          "type": "record"
        }
      },
      "name": "CollectionDocumentView"
    }
  },
  "version": "1.0.0"
}
```

---

### Delete document from collection

**`DELETE`** `/system/collections/document/delete/{name}/{doc_id}`

Delete document from collection

- **Handler:** `system:collections:document:delete`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7976-b71d-104ba1ce3344": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-74a1-8364-9164587612df"
      },
      "type": "object"
    }
  },
  "name": "CollectionDocDeleteInput",
  "schemas": {
    "019fba9e-d801-74a1-8364-9164587612df": {
      "fields": {
        "019fba9e-d801-7740-bf3e-066e46d9c393": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-7b68-9ea0-8c56419834fc": {
          "name": "doc_id",
          "type": "string"
        }
      },
      "name": "arguments"
    }
  },
  "version": "1.0.0"
}
```

---

### Update documents by filter

**`PATCH`** `/system/collections/document/update_many/{name}`

Update documents by filter

- **Handler:** `system:collections:document:update_many`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-784f-ab5f-f83499827061": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7966-b1ba-23831b899f31"
      },
      "type": "object"
    },
    "019fba9e-d802-776e-a596-dcd5addcaf2f": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "CollectionDocUpdateManyInput",
  "schemas": {
    "019fba9e-d801-7966-b1ba-23831b899f31": {
      "fields": {
        "019fba9e-d801-71ff-9779-a57ccad0f34e": {
          "name": "name",
          "type": "string"
        }
      },
      "name": "arguments"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-756e-b974-7e7d15228344": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-73d4-b7f0-032eade8ac49"
      },
      "type": "object"
    }
  },
  "name": "CollectionDocumentOutput",
  "schemas": {
    "019fba9e-d801-73d4-b7f0-032eade8ac49": {
      "fields": {
        "019fba9e-d801-75bd-b2f1-254450194929": {
          "name": "id",
          "type": "string"
        },
        "019fba9e-d802-7b6e-87cc-f0e14d480753": {
          "name": "data",
          "type": "record"
        }
      },
      "name": "CollectionDocumentView"
    }
  },
  "version": "1.0.0"
}
```

---

## _user

### Query users collection

**`GET`** `/system/collections/_user/read`

Query users collection

- **Handler:** `system:collections:_user:read`
- **Internal:** Yes

---

## _api_key

### Query API keys collection

**`GET`** `/system/collections/_api_key/read`

Query API keys collection

- **Handler:** `system:collections:_api_key:read`
- **Internal:** Yes

---

## _operation_policy

### Query policy operations

**`GET`** `/system/collections/_operation_policy/read`

Query policy operations

- **Handler:** `system:collections:_operation_policy:read`
- **Internal:** Yes

---

## _iam_rule

### Query policy rules

**`GET`** `/system/collections/_iam_rule/read`

Query policy rules

- **Handler:** `system:collections:_iam_rule:read`
- **Internal:** Yes

---

## _access_log

### Query access logs

**`GET`** `/system/collections/_access_log/read`

Query access logs

- **Handler:** `system:collections:_access_log:read`
- **Internal:** Yes

---

## user

### Query users collection

**`POST`** `/system/collections/user/query`

Query users collection

- **Handler:** `system:collections:user:query`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-75db-991f-aa2ba836b69f": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "UserQueryInput",
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-737d-abf3-b94212d8f59e": {
      "name": "page",
      "schema": {
        "id": "019fba9e-d801-790b-809a-c273c52e3c8d"
      },
      "type": "object"
    }
  },
  "name": "UserQueryOutput",
  "schemas": {
    "019fba9e-d801-790b-809a-c273c52e3c8d": {
      "fields": {
        "019fba9e-d801-782c-8285-d8a4bfec151f": {
          "name": "documents",
          "schema": {
            "id": "019fba9e-d802-749b-91cc-9cd462f81fca"
          },
          "type": "array"
        },
        "019fba9e-d802-742a-8f20-04801c506710": {
          "name": "pagination",
          "schema": {
            "id": "019fba9e-d804-7638-8287-15286a7f65df"
          },
          "type": "object"
        }
      },
      "name": "page"
    },
    "019fba9e-d802-749b-91cc-9cd462f81fca": {
      "fields": {
        "019fba9e-d801-7331-8e2d-5f4c0035eb16": {
          "name": "permissions",
          "schema": {
            "type": "string"
          },
          "type": "array"
        },
        "019fba9e-d802-73eb-b092-7c108ace176f": {
          "name": "_id_",
          "required": true,
          "type": "string"
        },
        "019fba9e-d803-7973-aca5-44940bc84719": {
          "name": "email",
          "required": true,
          "type": "string"
        },
        "019fba9e-d804-7d2d-a5c6-9afe30868a8f": {
          "name": "name",
          "required": true,
          "type": "string"
        },
        "019fba9e-d805-79e0-9a21-ba73efe62af3": {
          "name": "_metadata_",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d803-7633-8e3c-a079dcfbdec1"
          },
          "type": "object"
        },
        "019fba9e-d806-7735-a266-af44b9a91699": {
          "name": "data",
          "type": "record"
        },
        "019fba9e-d807-77b4-9dde-d63dc92f9a12": {
          "default": -1,
          "name": "disabled",
          "nullable": true,
          "type": "integer"
        },
        "019fba9e-d808-7830-9125-cdd576e3aed5": {
          "name": "settings",
          "type": "record"
        },
        "019fba9e-d809-75c5-a720-20a4c97ee310": {
          "name": "tenant_id",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d80a-7b42-8376-55574a35952b": {
          "default": 0,
          "name": "token_version",
          "nullable": true,
          "type": "integer"
        },
        "019fba9e-d80b-7664-b151-cfabad472276": {
          "name": "verified",
          "nullable": true,
          "type": "boolean"
        }
      },
      "name": "UserPublic"
    },
    "019fba9e-d803-7633-8e3c-a079dcfbdec1": {
      "fields": {
        "019fba9e-d801-7139-997e-00c758fab32a": {
          "name": "checksum",
          "required": true,
          "type": "string"
        },
        "019fba9e-d802-7cb8-a3c7-65286b7b35fc": {
          "name": "created",
          "required": true,
          "type": "string"
        },
        "019fba9e-d803-71fd-88ea-9fbd46ba2286": {
          "name": "updated",
          "required": true,
          "type": "string"
        },
        "019fba9e-d804-723e-9a25-841db4a29be2": {
          "name": "signature",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d805-7271-a92f-23787b56936a": {
          "name": "trace_id",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d806-76f6-81fb-00e9d06e12f3": {
          "name": "version",
          "required": true,
          "type": "number"
        }
      },
      "name": "SystemUserMetadata"
    },
    "019fba9e-d804-7638-8287-15286a7f65df": {
      "fields": {
        "019fba9e-d801-7124-adbc-a768c7954ff5": {
          "name": "total",
          "type": "integer"
        },
        "019fba9e-d802-7eba-902a-12b4e71bc913": {
          "name": "cursor",
          "type": "string"
        },
        "019fba9e-d803-7e1b-bf0a-57f095fe8536": {
          "name": "limit",
          "type": "integer"
        }
      },
      "name": "pagination"
    }
  },
  "version": "1.0.0"
}
```

---

## audit_log

### Query audit logs

**`POST`** `/system/collections/audit_log/query`

Query audit logs

- **Handler:** `system:collections:audit_log:query`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7cd3-92b8-32f968c4a1b9": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "LogQueryInput",
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-712b-9b7f-63a8e2f14b63": {
      "name": "page",
      "schema": {
        "id": "019fba9e-d801-779d-b07a-a5e84a8f31b6"
      },
      "type": "object"
    }
  },
  "name": "LogQueryOutput",
  "schemas": {
    "019fba9e-d801-779d-b07a-a5e84a8f31b6": {
      "fields": {
        "019fba9e-d801-7b7f-a1de-c115face7ef7": {
          "name": "documents",
          "schema": {
            "id": "019fba9e-d802-7201-a3bd-28fef07fd291"
          },
          "type": "array"
        },
        "019fba9e-d802-78c2-aead-94e722f2cd9a": {
          "name": "pagination",
          "schema": {
            "id": "019fba9e-d803-7002-8682-0130ce17ee4c"
          },
          "type": "object"
        }
      },
      "name": "AuditLogPageView"
    },
    "019fba9e-d802-7201-a3bd-28fef07fd291": {
      "fields": {
        "019fba9e-d801-7485-ae8c-1a4ca242f840": {
          "name": "event_id",
          "type": "string"
        },
        "019fba9e-d802-704d-b8c7-dea434cf4e64": {
          "name": "occurred_at",
          "type": "string"
        },
        "019fba9e-d803-7c4b-8655-6218cbc1fb0e": {
          "name": "recorded_at",
          "type": "string"
        },
        "019fba9e-d804-70eb-88b5-92a380b11234": {
          "name": "trace_id",
          "type": "string"
        },
        "019fba9e-d805-7333-96ed-e6482656fc71": {
          "name": "request_id",
          "type": "string"
        },
        "019fba9e-d806-7b14-b0c8-0fda3efd4350": {
          "name": "actor_id",
          "type": "string"
        },
        "019fba9e-d807-7c94-af75-d7f5c4d232bd": {
          "name": "actor_type",
          "type": "string"
        },
        "019fba9e-d808-7f05-a5e2-2e273eb6b282": {
          "name": "on_behalf_of_id",
          "type": "string"
        },
        "019fba9e-d809-7459-aa1c-374f5ccd84eb": {
          "name": "auth_method",
          "type": "string"
        },
        "019fba9e-d80a-7296-be55-dd30392619c0": {
          "name": "session_id",
          "type": "string"
        },
        "019fba9e-d80b-74f8-b1db-00d7f36f91ab": {
          "name": "operation",
          "type": "string"
        },
        "019fba9e-d80c-7a63-85e6-ad537dccb368": {
          "name": "resource_type",
          "type": "string"
        },
        "019fba9e-d80d-77d9-aaf3-396fd0c5020e": {
          "name": "resource_id",
          "type": "string"
        },
        "019fba9e-d80e-7f26-8156-7ee034c9bf1b": {
          "name": "event_name",
          "type": "string"
        },
        "019fba9e-d80f-7552-82ba-0bde23e41b6f": {
          "name": "status",
          "type": "string"
        },
        "019fba9e-d810-7607-bc0a-e6cdcd7d1b8e": {
          "name": "severity",
          "type": "string"
        },
        "019fba9e-d811-743c-9345-6c189da5a837": {
          "name": "error_code",
          "type": "string"
        },
        "019fba9e-d812-7ebe-8814-25912ae2f583": {
          "name": "error_message",
          "type": "string"
        },
        "019fba9e-d813-7a45-91ad-c68b1fd86718": {
          "name": "latency_ms",
          "type": "integer"
        },
        "019fba9e-d814-7bcf-a324-b1a072d3c05d": {
          "name": "source_ip",
          "type": "string"
        },
        "019fba9e-d815-7545-942a-70947361c761": {
          "name": "user_agent",
          "type": "string"
        },
        "019fba9e-d816-7c7c-86ab-65faca694073": {
          "name": "service_name",
          "type": "string"
        },
        "019fba9e-d817-75db-b2b6-60fcf64ceb98": {
          "name": "region",
          "type": "string"
        }
      },
      "name": "AuditLogEntryView"
    },
    "019fba9e-d803-7002-8682-0130ce17ee4c": {
      "fields": {
        "019fba9e-d801-741f-9d0c-34c7a002eccf": {
          "name": "total",
          "type": "integer"
        },
        "019fba9e-d802-7778-884c-90a034fbf134": {
          "name": "cursor",
          "type": "string"
        },
        "019fba9e-d803-7d01-9cd4-78a94112d53f": {
          "name": "limit",
          "type": "integer"
        }
      },
      "name": "AuditPaginationView"
    }
  },
  "version": "1.0.0"
}
```

---

## operation_policy

### Query operation policies

**`POST`** `/system/collections/operation_policy/query`

Query operation policies

- **Handler:** `system:collections:operation_policy:query`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7a1a-8e4a-ea798b254ebf": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "CollectionPolicyQueryInput",
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-74c1-9021-d829fb686a87": {
      "name": "page",
      "type": "record"
    }
  },
  "name": "CollectionQueryOutput",
  "version": "1.0.0"
}
```

---

## view

### Create view backed by a stored query

**`POST`** `/system/collections/view/create/{name}`

Create view backed by a stored query

- **Handler:** `system:collections:view:create`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-74b9-9cff-dbc8c6c03c7e": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-78a7-9f24-cff92d23ffb7"
      },
      "type": "object"
    },
    "019fba9e-d802-7e53-9301-ca402ecfdde7": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "CollectionViewCreateInput",
  "schemas": {
    "019fba9e-d801-78a7-9f24-cff92d23ffb7": {
      "fields": {
        "019fba9e-d801-7994-adc0-8269a1b84642": {
          "name": "name",
          "type": "string"
        }
      },
      "name": "arguments"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7cd7-affc-a1176ac4fb67": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-70ab-9871-c420602d141e"
      },
      "type": "object"
    }
  },
  "name": "CollectionViewOutput",
  "schemas": {
    "019fba9e-d801-70ab-9871-c420602d141e": {
      "fields": {
        "019fba9e-d801-7226-831e-772d5bc17054": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-7635-ba13-6c7ae72b891a": {
          "name": "materialized",
          "type": "boolean"
        },
        "019fba9e-d803-722a-a61e-b304a198640d": {
          "name": "target",
          "type": "string"
        }
      },
      "name": "CollectionViewView"
    }
  },
  "version": "1.0.0"
}
```

---

### Refresh materialized view snapshot

**`PATCH`** `/system/collections/view/refresh/{name}`

Refresh materialized view snapshot

- **Handler:** `system:collections:view:refresh`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7f14-bbc8-631ee56e7a69": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-78c8-905c-07409954a0bd"
      },
      "type": "object"
    }
  },
  "name": "CollectionViewRefreshInput",
  "schemas": {
    "019fba9e-d801-78c8-905c-07409954a0bd": {
      "fields": {
        "019fba9e-d801-7e55-a799-988451e45b09": {
          "name": "name",
          "type": "string"
        }
      },
      "name": "arguments"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7cd7-affc-a1176ac4fb67": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-70ab-9871-c420602d141e"
      },
      "type": "object"
    }
  },
  "name": "CollectionViewOutput",
  "schemas": {
    "019fba9e-d801-70ab-9871-c420602d141e": {
      "fields": {
        "019fba9e-d801-7226-831e-772d5bc17054": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-7635-ba13-6c7ae72b891a": {
          "name": "materialized",
          "type": "boolean"
        },
        "019fba9e-d803-722a-a61e-b304a198640d": {
          "name": "target",
          "type": "string"
        }
      },
      "name": "CollectionViewView"
    }
  },
  "version": "1.0.0"
}
```

---
