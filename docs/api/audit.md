# Audit API

## log

### Stream audit log entries in real-time

**`GET`** `/system/audit/log/stream`

Stream audit log entries in real-time

- **Handler:** `system:audit:log:stream`

#### Request Body

```json
{
  "name": "LogStreamInput",
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7b91-b772-a27388026b15": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7201-a3bd-28fef07fd291"
      },
      "type": "object"
    }
  },
  "name": "LogStreamOutput",
  "schemas": {
    "019fba9e-d801-7201-a3bd-28fef07fd291": {
      "fields": {
        "019fba9e-d801-7c4b-8018-b236315cb198": {
          "name": "event_id",
          "type": "string"
        },
        "019fba9e-d802-7227-ae47-edc68b590043": {
          "name": "occurred_at",
          "type": "string"
        },
        "019fba9e-d803-76fc-a501-63d94fd4405f": {
          "name": "recorded_at",
          "type": "string"
        },
        "019fba9e-d804-710c-8654-f5cd96ec8c2f": {
          "name": "trace_id",
          "type": "string"
        },
        "019fba9e-d805-792b-bdc3-c904df15c731": {
          "name": "request_id",
          "type": "string"
        },
        "019fba9e-d806-7645-a394-63c0d2119c91": {
          "name": "actor_id",
          "type": "string"
        },
        "019fba9e-d807-7f2f-beea-37f578cf07af": {
          "name": "actor_type",
          "type": "string"
        },
        "019fba9e-d808-72cf-aee0-786bb02fe1f1": {
          "name": "on_behalf_of_id",
          "type": "string"
        },
        "019fba9e-d809-7a5d-8ec5-7b95199edd0a": {
          "name": "auth_method",
          "type": "string"
        },
        "019fba9e-d80a-7cfe-b273-ab3a24a4ebf0": {
          "name": "session_id",
          "type": "string"
        },
        "019fba9e-d80b-7043-9569-7a587dab3a33": {
          "name": "operation",
          "type": "string"
        },
        "019fba9e-d80c-772f-b367-ca341f3c7223": {
          "name": "resource_type",
          "type": "string"
        },
        "019fba9e-d80d-7746-a61a-6278610a8c94": {
          "name": "resource_id",
          "type": "string"
        },
        "019fba9e-d80e-71b6-9462-26f0a26a2c06": {
          "name": "event_name",
          "type": "string"
        },
        "019fba9e-d80f-7781-954f-7f94aaea436b": {
          "name": "status",
          "type": "string"
        },
        "019fba9e-d810-7d24-a1d6-f8103bc459b6": {
          "name": "severity",
          "type": "string"
        },
        "019fba9e-d811-7905-893d-394b0ab172c2": {
          "name": "error_code",
          "type": "string"
        },
        "019fba9e-d812-7d68-bb0f-2bd4789c8fc9": {
          "name": "error_message",
          "type": "string"
        },
        "019fba9e-d813-71f0-a316-60db096d4edb": {
          "name": "latency_ms",
          "type": "integer"
        },
        "019fba9e-d814-70c3-811f-2006b5ed51fb": {
          "name": "source_ip",
          "type": "string"
        },
        "019fba9e-d815-7ea7-aa8c-83754b92ed3c": {
          "name": "user_agent",
          "type": "string"
        },
        "019fba9e-d816-72d5-b39d-76fa977cbba8": {
          "name": "service_name",
          "type": "string"
        },
        "019fba9e-d817-7a9a-a088-5d6fe5d7a160": {
          "name": "region",
          "type": "string"
        }
      },
      "name": "AuditLogEntryView"
    }
  },
  "version": "1.0.0"
}
```

---

### Export audit logs

**`PATCH`** `/system/audit/log/export`

Export audit logs

- **Handler:** `system:audit:log:export`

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
