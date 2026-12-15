# Blobs API

## namespace

### List blob namespaces

**`POST`** `/system/blobs/namespace/list`

List blob namespaces

- **Handler:** `system:blobs:namespace:list`

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7700-b9e7-adbbbe2fad32": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7191-aa37-7a3d8a0fb4a5"
      },
      "type": "object"
    }
  },
  "name": "NamespaceListOutput",
  "schemas": {
    "019fba9e-d801-7191-aa37-7a3d8a0fb4a5": {
      "fields": {
        "019fba9e-d801-7477-89a5-30fcd58b4fcf": {
          "name": "namespaces",
          "schema": {
            "id": "019fba9e-d802-7fe1-becd-88ddfd2bca26"
          },
          "type": "array"
        }
      },
      "name": "NamespaceListDocument"
    },
    "019fba9e-d802-7fe1-becd-88ddfd2bca26": {
      "fields": {
        "019fba9e-d801-75cb-866f-42d408a16ccd": {
          "name": "id",
          "type": "string"
        },
        "019fba9e-d802-7f12-801d-b313b8def8ff": {
          "name": "display_name",
          "type": "string"
        },
        "019fba9e-d803-7d5f-bcd0-f657099313fc": {
          "name": "public",
          "type": "boolean"
        },
        "019fba9e-d804-76c5-a93f-d90615df4a2e": {
          "name": "custom",
          "schema": {
            "type": "string"
          },
          "type": "record"
        }
      },
      "name": "NamespaceView"
    }
  },
  "version": "1.0.0"
}
```

---

### Create a blob namespace

**`POST`** `/system/blobs/namespace/create/{ns}`

Create a blob namespace

- **Handler:** `system:blobs:namespace:create`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7a32-971d-b0774731a6b5": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7f27-bbd7-ecfc5b7c6661"
      },
      "type": "object"
    },
    "019fba9e-d802-78ea-a9db-82232eb2008a": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d802-727b-ac9a-fe377edce29a"
      },
      "type": "object"
    }
  },
  "name": "NsCreateInput",
  "schemas": {
    "019fba9e-d801-7f27-bbd7-ecfc5b7c6661": {
      "fields": {
        "019fba9e-d801-713d-a59b-8de696c4511c": {
          "name": "ns",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-727b-ac9a-fe377edce29a": {
      "fields": {
        "019fba9e-d801-7d67-9f95-37ff3cfbec7c": {
          "name": "display_name",
          "type": "string"
        },
        "019fba9e-d802-72ac-ad3a-677b7070deca": {
          "name": "public",
          "type": "boolean"
        },
        "019fba9e-d803-7b85-9bdb-1e19fbfbb57d": {
          "name": "custom",
          "schema": {
            "type": "string"
          },
          "type": "record"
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
    "019fba9e-d801-7beb-a9e4-93d2f1b9bc28": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7fe1-becd-88ddfd2bca26"
      },
      "type": "object"
    }
  },
  "name": "NamespaceOutput",
  "schemas": {
    "019fba9e-d801-7fe1-becd-88ddfd2bca26": {
      "fields": {
        "019fba9e-d801-78f9-82bc-44addeae9c74": {
          "name": "id",
          "type": "string"
        },
        "019fba9e-d802-783b-a8f3-254c3fc0bfc5": {
          "name": "display_name",
          "type": "string"
        },
        "019fba9e-d803-7799-8a43-7f232768aa01": {
          "name": "public",
          "type": "boolean"
        },
        "019fba9e-d804-7be2-8c9a-b5ac66789d50": {
          "name": "custom",
          "schema": {
            "type": "string"
          },
          "type": "record"
        }
      },
      "name": "NamespaceView"
    }
  },
  "version": "1.0.0"
}
```

---

### Delete a blob namespace

**`DELETE`** `/system/blobs/namespace/delete/{ns}`

Delete a blob namespace

- **Handler:** `system:blobs:namespace:delete`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7c85-b7cc-2e9b32cb0ebd": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-701d-af86-a929848c820e"
      },
      "type": "object"
    },
    "019fba9e-d802-7663-bd9a-673173df4793": {
      "name": "modifiers",
      "schema": {
        "id": "019fba9e-d802-7a5b-bbc8-e5627f22bb7e"
      },
      "type": "object"
    }
  },
  "name": "NsDeleteInput",
  "schemas": {
    "019fba9e-d801-701d-af86-a929848c820e": {
      "fields": {
        "019fba9e-d801-705b-a107-ab0ee0c3eaaf": {
          "name": "ns",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-7a5b-bbc8-e5627f22bb7e": {
      "fields": {
        "019fba9e-d801-7850-bcfd-a3021ee53916": {
          "name": "force",
          "type": "string"
        }
      },
      "name": "modifiers"
    }
  },
  "version": "1.0.0"
}
```

---

### Get namespace stats

**`POST`** `/system/blobs/namespace/stats/{ns}`

Get namespace stats

- **Handler:** `system:blobs:namespace:stats`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7c68-8d5f-07d865884be0": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7f82-8f50-f973b6e1e846"
      },
      "type": "object"
    }
  },
  "name": "NsInput",
  "schemas": {
    "019fba9e-d801-7f82-8f50-f973b6e1e846": {
      "fields": {
        "019fba9e-d801-74d1-b26e-f15f5a4cb16a": {
          "name": "ns",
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
    "019fba9e-d801-7c2e-a493-66c8d88b0e5f": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7985-8120-f79669d0396f"
      },
      "type": "object"
    }
  },
  "name": "NamespaceStatsOutput",
  "schemas": {
    "019fba9e-d801-7985-8120-f79669d0396f": {
      "fields": {
        "019fba9e-d801-7132-a0bc-a8a6ecc09d06": {
          "name": "namespace_id",
          "type": "string"
        },
        "019fba9e-d802-7c22-a069-be5db75a32bd": {
          "name": "blob_count",
          "type": "integer"
        },
        "019fba9e-d803-7e51-bbb8-01438cf958da": {
          "name": "bytes_stored",
          "type": "integer"
        },
        "019fba9e-d804-7d75-b03c-2f5cdd06a3de": {
          "name": "bytes_physical",
          "type": "integer"
        },
        "019fba9e-d805-7495-b114-c056b28ebacf": {
          "name": "chunk_count",
          "type": "integer"
        },
        "019fba9e-d806-7393-a3e1-48459f3821fd": {
          "name": "dead_bytes",
          "type": "integer"
        },
        "019fba9e-d807-7874-a8f4-5a9ebf2b0278": {
          "name": "dead_chunks",
          "type": "integer"
        },
        "019fba9e-d808-794e-aff2-26b3e5729e3d": {
          "name": "segment_count",
          "type": "integer"
        }
      },
      "name": "NamespaceStatsDocument"
    }
  },
  "version": "1.0.0"
}
```

---

### Verify namespace integrity

**`POST`** `/system/blobs/namespace/verify/{ns}`

Verify namespace integrity

- **Handler:** `system:blobs:namespace:verify`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7c68-8d5f-07d865884be0": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7f82-8f50-f973b6e1e846"
      },
      "type": "object"
    }
  },
  "name": "NsInput",
  "schemas": {
    "019fba9e-d801-7f82-8f50-f973b6e1e846": {
      "fields": {
        "019fba9e-d801-74d1-b26e-f15f5a4cb16a": {
          "name": "ns",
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
    "019fba9e-d801-79fa-a172-92a60edab78d": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7720-b6ef-af9e4884dba7"
      },
      "type": "object"
    }
  },
  "name": "NamespaceVerifyOutput",
  "schemas": {
    "019fba9e-d801-7720-b6ef-af9e4884dba7": {
      "fields": {
        "019fba9e-d801-7e86-a432-777c9ab47abd": {
          "name": "namespace_id",
          "type": "string"
        },
        "019fba9e-d802-7e9f-8d50-bbcc89b38e8d": {
          "name": "ok",
          "type": "boolean"
        },
        "019fba9e-d803-76b9-94df-45292e38f778": {
          "name": "message",
          "type": "string"
        }
      },
      "name": "NamespaceVerifyDocument"
    }
  },
  "version": "1.0.0"
}
```

---

### Compact a namespace to reclaim space

**`POST`** `/system/blobs/namespace/compact/{ns}`

Compact a namespace to reclaim space

- **Handler:** `system:blobs:namespace:compact`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7c68-8d5f-07d865884be0": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7f82-8f50-f973b6e1e846"
      },
      "type": "object"
    }
  },
  "name": "NsInput",
  "schemas": {
    "019fba9e-d801-7f82-8f50-f973b6e1e846": {
      "fields": {
        "019fba9e-d801-74d1-b26e-f15f5a4cb16a": {
          "name": "ns",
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
    "019fba9e-d801-7e59-96da-f5da855f9733": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-74f9-ad55-1649242f9aff"
      },
      "type": "object"
    }
  },
  "name": "CompactResultOutput",
  "schemas": {
    "019fba9e-d801-74f9-ad55-1649242f9aff": {
      "fields": {
        "019fba9e-d801-7397-9f10-7155b9b5f712": {
          "name": "blobs_removed",
          "type": "integer"
        },
        "019fba9e-d802-74ae-af9f-3360dc0f1337": {
          "name": "chunks_removed",
          "type": "integer"
        },
        "019fba9e-d803-728c-876f-728ba0c82889": {
          "name": "bytes_freed",
          "type": "integer"
        },
        "019fba9e-d804-71a3-bdcc-9f5d35d68c4d": {
          "name": "segments_compacted",
          "type": "integer"
        }
      },
      "name": "CompactResultDocument"
    }
  },
  "version": "1.0.0"
}
```

---

### Compact every blob namespace (nightly maintenance)

**`POST`** `/system/blobs/namespace/compact/all`

Compact every blob namespace (nightly maintenance)

- **Handler:** `system:blobs:namespace:compact:all`
- **Internal:** Yes

#### Response

```json
{
  "fields": {
    "019fba9e-d801-741e-b145-bfb85124445f": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7771-811f-73177283380a"
      },
      "type": "object"
    }
  },
  "name": "CompactAllResultOutput",
  "schemas": {
    "019fba9e-d801-7771-811f-73177283380a": {
      "fields": {
        "019fba9e-d801-7aee-94ef-d9eff8699307": {
          "name": "namespaces_compacted",
          "type": "integer"
        },
        "019fba9e-d802-79e8-bfce-bf12bfac34ed": {
          "name": "namespaces_skipped",
          "type": "integer"
        },
        "019fba9e-d803-7f29-ae83-d61bdb26a0a5": {
          "name": "failed",
          "type": "integer"
        },
        "019fba9e-d804-752e-96f6-26c9e1688005": {
          "name": "blobs_removed",
          "type": "integer"
        },
        "019fba9e-d805-7ae5-980e-ac057d5f827a": {
          "name": "chunks_removed",
          "type": "integer"
        },
        "019fba9e-d806-7494-86bb-8ad067fbbfe5": {
          "name": "bytes_freed",
          "type": "integer"
        },
        "019fba9e-d807-7ff5-978d-f879b5cb74ec": {
          "name": "segments_compacted",
          "type": "integer"
        },
        "019fba9e-d808-72a6-a24e-4eaa9ba5178f": {
          "name": "failures",
          "schema": {
            "type": "string"
          },
          "type": "array"
        }
      },
      "name": "CompactAllResultDocument"
    }
  },
  "version": "1.0.0"
}
```

---

## blob

### List blobs in a namespace

**`POST`** `/system/blobs/blob/list/{ns}`

List blobs in a namespace

- **Handler:** `system:blobs:blob:list`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7e62-be8c-c5128ecf8a50": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7bb5-a784-ac7670ba56cd"
      },
      "type": "object"
    },
    "019fba9e-d802-7b51-b062-2289ebb61095": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d802-7dbb-a1f5-d5bc8c238896"
      },
      "type": "object"
    }
  },
  "name": "BlobListInput",
  "schemas": {
    "019fba9e-d801-7bb5-a784-ac7670ba56cd": {
      "fields": {
        "019fba9e-d801-76e1-bca4-f540884d4cab": {
          "name": "ns",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-7dbb-a1f5-d5bc8c238896": {
      "fields": {
        "019fba9e-d801-78e5-85f5-679f7ad34763": {
          "name": "prefix",
          "type": "string"
        },
        "019fba9e-d802-7cd8-9b3b-96c6593ade82": {
          "name": "limit",
          "type": "integer"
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
    "019fba9e-d801-7b1a-9ab3-963816405e7b": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-71e2-b7e0-3314e75fbe31"
      },
      "type": "object"
    }
  },
  "name": "BlobListOutput",
  "schemas": {
    "019fba9e-d801-71e2-b7e0-3314e75fbe31": {
      "fields": {
        "019fba9e-d801-758f-9ca2-71d7bb42decb": {
          "name": "blobs",
          "schema": {
            "id": "019fba9e-d802-7c81-865d-ace65a49b0b6"
          },
          "type": "array"
        }
      },
      "name": "BlobListDocument"
    },
    "019fba9e-d802-7c81-865d-ace65a49b0b6": {
      "fields": {
        "019fba9e-d801-73f8-9a75-96b2bcb1628b": {
          "name": "key",
          "type": "string"
        },
        "019fba9e-d802-783a-aba6-94795c5e7a8a": {
          "name": "namespace_id",
          "type": "string"
        },
        "019fba9e-d803-7e02-9d3a-c7f0e411c6e2": {
          "name": "content_type",
          "type": "string"
        },
        "019fba9e-d804-759e-ae9d-4620939d26f7": {
          "name": "size",
          "type": "integer"
        },
        "019fba9e-d805-7f97-9294-054ea9710d34": {
          "name": "created_at",
          "type": "string"
        },
        "019fba9e-d806-7c48-b4bb-bb69b44b5636": {
          "name": "updated_at",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d807-7da3-93e7-afc32de842be": {
          "name": "custom",
          "schema": {
            "type": "string"
          },
          "type": "record"
        },
        "019fba9e-d808-7d7e-8130-b6f3bf04a5b2": {
          "name": "etag",
          "type": "string"
        }
      },
      "name": "BlobMetaView"
    }
  },
  "version": "1.0.0"
}
```

---

### Get blob metadata

**`POST`** `/system/blobs/blob/head/{ns}/{key*}`

Get blob metadata

- **Handler:** `system:blobs:blob:head`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7c87-9f97-6631b843c4de": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-798f-bf9d-bd8e1b4e9015"
      },
      "type": "object"
    }
  },
  "name": "BlobKeyInput",
  "schemas": {
    "019fba9e-d801-798f-bf9d-bd8e1b4e9015": {
      "fields": {
        "019fba9e-d801-7d98-b7db-ff301bc3f6f8": {
          "name": "ns",
          "type": "string"
        },
        "019fba9e-d802-7fa1-b247-5d7bbd19a579": {
          "name": "key",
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
    "019fba9e-d801-7262-8fa8-2a7f5cee758a": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7c81-865d-ace65a49b0b6"
      },
      "type": "object"
    }
  },
  "name": "BlobMetaOutput",
  "schemas": {
    "019fba9e-d801-7c81-865d-ace65a49b0b6": {
      "fields": {
        "019fba9e-d801-76c9-89d5-437fc4973fbc": {
          "name": "key",
          "type": "string"
        },
        "019fba9e-d802-7623-81b4-08967c580662": {
          "name": "namespace_id",
          "type": "string"
        },
        "019fba9e-d803-7e96-a13b-35c62a61fdd3": {
          "name": "content_type",
          "type": "string"
        },
        "019fba9e-d804-7c47-8f13-d0602919755c": {
          "name": "size",
          "type": "integer"
        },
        "019fba9e-d805-76d1-a3ac-e4d3c667285c": {
          "name": "created_at",
          "type": "string"
        },
        "019fba9e-d806-79c1-a613-8550f640e1ca": {
          "name": "updated_at",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d807-790b-9092-d287b50827db": {
          "name": "custom",
          "schema": {
            "type": "string"
          },
          "type": "record"
        },
        "019fba9e-d808-7b2b-afa4-b50dc268cb4c": {
          "name": "etag",
          "type": "string"
        }
      },
      "name": "BlobMetaView"
    }
  },
  "version": "1.0.0"
}
```

---

### Upload a blob

**`POST`** `/system/blobs/blob/upload/{ns}/{key*}`

Upload a blob

- **Handler:** `system:blobs:blob:upload`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7ddd-bf55-47b937c85c5a": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-738f-b196-508354c567c0"
      },
      "type": "object"
    },
    "019fba9e-d802-78f9-8b46-0949992c4045": {
      "name": "context",
      "schema": {
        "id": "019fba9e-d802-74e4-9712-b1aa08b5bc0c"
      },
      "type": "object"
    },
    "019fba9e-d803-7713-b2af-78b047b0f2cc": {
      "name": "modifiers",
      "schema": {
        "id": "019fba9e-d803-7993-b07e-dad140662141"
      },
      "type": "object"
    },
    "019fba9e-d804-7f2c-a4cb-cd0b1897fae1": {
      "name": "payload",
      "type": "bytes"
    }
  },
  "name": "BlobUploadInput",
  "schemas": {
    "019fba9e-d801-738f-b196-508354c567c0": {
      "fields": {
        "019fba9e-d801-7409-b3b1-228300c477e1": {
          "name": "ns",
          "type": "string"
        },
        "019fba9e-d802-737b-a3bf-c170282e12ed": {
          "name": "key",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-74e4-9712-b1aa08b5bc0c": {
      "fields": {
        "019fba9e-d801-784c-adc8-1772c12e3dbe": {
          "name": "content_type",
          "type": "string"
        }
      },
      "name": "context"
    },
    "019fba9e-d803-7993-b07e-dad140662141": {
      "fields": {
        "019fba9e-d801-7af9-906f-5685d4cae246": {
          "name": "overwrite",
          "type": "string"
        }
      },
      "name": "modifiers"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7262-8fa8-2a7f5cee758a": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7c81-865d-ace65a49b0b6"
      },
      "type": "object"
    }
  },
  "name": "BlobMetaOutput",
  "schemas": {
    "019fba9e-d801-7c81-865d-ace65a49b0b6": {
      "fields": {
        "019fba9e-d801-76c9-89d5-437fc4973fbc": {
          "name": "key",
          "type": "string"
        },
        "019fba9e-d802-7623-81b4-08967c580662": {
          "name": "namespace_id",
          "type": "string"
        },
        "019fba9e-d803-7e96-a13b-35c62a61fdd3": {
          "name": "content_type",
          "type": "string"
        },
        "019fba9e-d804-7c47-8f13-d0602919755c": {
          "name": "size",
          "type": "integer"
        },
        "019fba9e-d805-76d1-a3ac-e4d3c667285c": {
          "name": "created_at",
          "type": "string"
        },
        "019fba9e-d806-79c1-a613-8550f640e1ca": {
          "name": "updated_at",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d807-790b-9092-d287b50827db": {
          "name": "custom",
          "schema": {
            "type": "string"
          },
          "type": "record"
        },
        "019fba9e-d808-7b2b-afa4-b50dc268cb4c": {
          "name": "etag",
          "type": "string"
        }
      },
      "name": "BlobMetaView"
    }
  },
  "version": "1.0.0"
}
```

---

### Download a blob

**`GET`** `/system/blobs/blob/download/{ns}/{key*}`

Download a blob

- **Handler:** `system:blobs:blob:download`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-76b2-9fa5-a0d4e09d0aa2": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7d43-acfc-22be572402de"
      },
      "type": "object"
    },
    "019fba9e-d802-7dd4-8395-356a1dd78d4e": {
      "name": "context",
      "schema": {
        "id": "019fba9e-d802-7ab7-9ac0-8f4d2cdfd2ed"
      },
      "type": "object"
    }
  },
  "name": "BlobDownloadInput",
  "schemas": {
    "019fba9e-d801-7d43-acfc-22be572402de": {
      "fields": {
        "019fba9e-d801-7c2f-8719-adc67530be3a": {
          "name": "ns",
          "type": "string"
        },
        "019fba9e-d802-7591-bd0e-a3e0e304e79b": {
          "name": "key",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-7ab7-9ac0-8f4d2cdfd2ed": {
      "fields": {
        "019fba9e-d801-769c-9467-536902f215d2": {
          "name": "range",
          "type": "string"
        },
        "019fba9e-d802-70bd-84a0-28d32da21589": {
          "name": "if_none_match",
          "type": "string"
        },
        "019fba9e-d803-7013-9912-f901c23a7f8a": {
          "name": "if_modified_since",
          "type": "string"
        }
      },
      "name": "context"
    }
  },
  "version": "1.0.0"
}
```

---

### Delete a blob

**`DELETE`** `/system/blobs/blob/delete/{ns}/{key*}`

Delete a blob

- **Handler:** `system:blobs:blob:delete`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7c87-9f97-6631b843c4de": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-798f-bf9d-bd8e1b4e9015"
      },
      "type": "object"
    }
  },
  "name": "BlobKeyInput",
  "schemas": {
    "019fba9e-d801-798f-bf9d-bd8e1b4e9015": {
      "fields": {
        "019fba9e-d801-7d98-b7db-ff301bc3f6f8": {
          "name": "ns",
          "type": "string"
        },
        "019fba9e-d802-7fa1-b247-5d7bbd19a579": {
          "name": "key",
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

### Update blob metadata

**`PATCH`** `/system/blobs/blob/update/{ns}/{key*}`

Update blob metadata

- **Handler:** `system:blobs:blob:update`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-79e8-b185-49cd88ebaf46": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7394-8d86-6947e436ffda"
      },
      "type": "object"
    },
    "019fba9e-d802-76f7-8fe4-ea1e30b0fe68": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d802-7368-b743-0afd35cb9cf0"
      },
      "type": "object"
    }
  },
  "name": "BlobUpdateInput",
  "schemas": {
    "019fba9e-d801-7394-8d86-6947e436ffda": {
      "fields": {
        "019fba9e-d801-7d44-a09c-a260470baa5e": {
          "name": "ns",
          "type": "string"
        },
        "019fba9e-d802-7336-99c0-df40b4ca0d9a": {
          "name": "key",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-7368-b743-0afd35cb9cf0": {
      "fields": {
        "019fba9e-d801-7b26-931f-6a326b6e795f": {
          "name": "custom",
          "schema": {
            "type": "string"
          },
          "type": "record"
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
    "019fba9e-d801-7262-8fa8-2a7f5cee758a": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7c81-865d-ace65a49b0b6"
      },
      "type": "object"
    }
  },
  "name": "BlobMetaOutput",
  "schemas": {
    "019fba9e-d801-7c81-865d-ace65a49b0b6": {
      "fields": {
        "019fba9e-d801-76c9-89d5-437fc4973fbc": {
          "name": "key",
          "type": "string"
        },
        "019fba9e-d802-7623-81b4-08967c580662": {
          "name": "namespace_id",
          "type": "string"
        },
        "019fba9e-d803-7e96-a13b-35c62a61fdd3": {
          "name": "content_type",
          "type": "string"
        },
        "019fba9e-d804-7c47-8f13-d0602919755c": {
          "name": "size",
          "type": "integer"
        },
        "019fba9e-d805-76d1-a3ac-e4d3c667285c": {
          "name": "created_at",
          "type": "string"
        },
        "019fba9e-d806-79c1-a613-8550f640e1ca": {
          "name": "updated_at",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d807-790b-9092-d287b50827db": {
          "name": "custom",
          "schema": {
            "type": "string"
          },
          "type": "record"
        },
        "019fba9e-d808-7b2b-afa4-b50dc268cb4c": {
          "name": "etag",
          "type": "string"
        }
      },
      "name": "BlobMetaView"
    }
  },
  "version": "1.0.0"
}
```

---

### Begin a resumable blob upload

**`POST`** `/system/blobs/blob/begin/{ns}`

Begin a resumable blob upload

- **Handler:** `system:blobs:blob:begin`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7883-b92d-21c7d8b9a943": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7481-8944-6a8fe9b4a5b7"
      },
      "type": "object"
    },
    "019fba9e-d802-75e4-8a4e-ce0db14abdf8": {
      "name": "modifiers",
      "schema": {
        "id": "019fba9e-d802-78ea-8702-b846d0bdc1e2"
      },
      "type": "object"
    },
    "019fba9e-d803-7f21-8423-a5b1111257c7": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d803-7112-8b0c-19dfa7d28279"
      },
      "type": "object"
    }
  },
  "name": "BlobBeginInput",
  "schemas": {
    "019fba9e-d801-7481-8944-6a8fe9b4a5b7": {
      "fields": {
        "019fba9e-d801-794f-b967-7f0882b155b4": {
          "name": "ns",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-78ea-8702-b846d0bdc1e2": {
      "fields": {
        "019fba9e-d801-7066-a33d-ec4a53a363e7": {
          "name": "overwrite",
          "type": "string"
        }
      },
      "name": "modifiers"
    },
    "019fba9e-d803-7112-8b0c-19dfa7d28279": {
      "fields": {
        "019fba9e-d801-723c-96fb-81661837f502": {
          "name": "key",
          "type": "string"
        },
        "019fba9e-d802-7819-bedd-b6452b77436e": {
          "name": "size",
          "type": "integer"
        },
        "019fba9e-d803-76fe-9c44-940e8d107c59": {
          "name": "content_type",
          "type": "string"
        },
        "019fba9e-d804-7d20-88a0-815c25adee0f": {
          "name": "block_size",
          "type": "integer"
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
    "019fba9e-d801-717b-a737-c6b2afac0a4a": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7de2-838b-debf14112604"
      },
      "type": "object"
    }
  },
  "name": "UploadBeginOutput",
  "schemas": {
    "019fba9e-d801-7de2-838b-debf14112604": {
      "fields": {
        "019fba9e-d801-7d88-b645-28bff2362d8e": {
          "name": "session_id",
          "type": "string"
        },
        "019fba9e-d802-78cd-b7d3-34b2fe3fd000": {
          "name": "key",
          "type": "string"
        },
        "019fba9e-d803-7ae6-adcb-7d3f9873d7d2": {
          "name": "offset",
          "type": "integer"
        },
        "019fba9e-d804-7def-a28e-c9786224cd13": {
          "name": "block_size",
          "type": "integer"
        }
      },
      "name": "UploadBeginDocument"
    }
  },
  "version": "1.0.0"
}
```

---

### Upload a chunk of a resumable blob upload

**`POST`** `/system/blobs/blob/chunk/{ns}`

Upload a chunk of a resumable blob upload

- **Handler:** `system:blobs:blob:chunk`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7b86-9c21-f8f9ce249e2b": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7eea-a016-00b242481e5e"
      },
      "type": "object"
    },
    "019fba9e-d802-7ec4-9eb4-630da2e1c04d": {
      "name": "context",
      "schema": {
        "id": "019fba9e-d802-7a98-a79d-2dae3ded5472"
      },
      "type": "object"
    },
    "019fba9e-d803-7f9c-a26c-859dbf38a1af": {
      "name": "payload",
      "type": "bytes"
    }
  },
  "name": "BlobChunkInput",
  "schemas": {
    "019fba9e-d801-7eea-a016-00b242481e5e": {
      "fields": {
        "019fba9e-d801-7268-84db-2266741fef98": {
          "name": "ns",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-7a98-a79d-2dae3ded5472": {
      "fields": {
        "019fba9e-d801-71e5-85df-83002d3b9254": {
          "name": "session_id",
          "type": "string"
        },
        "019fba9e-d802-73b0-a66d-507f5fbd1504": {
          "name": "offset",
          "type": "string"
        },
        "019fba9e-d803-700d-80e5-fcf363471ed9": {
          "name": "chunk_sha256",
          "type": "string"
        }
      },
      "name": "context"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7194-8108-f868f5f8c2d9": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7191-8c7f-aa69b40e881c"
      },
      "type": "object"
    }
  },
  "name": "UploadChunkOutput",
  "schemas": {
    "019fba9e-d801-7191-8c7f-aa69b40e881c": {
      "fields": {
        "019fba9e-d801-7516-9cd1-4ed25ba5d97e": {
          "name": "total",
          "type": "integer"
        }
      },
      "name": "UploadChunkDocument"
    }
  },
  "version": "1.0.0"
}
```

---

### Complete a resumable blob upload

**`POST`** `/system/blobs/blob/complete/{ns}`

Complete a resumable blob upload

- **Handler:** `system:blobs:blob:complete`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7191-a4bc-1cd2330e498e": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7e54-b485-fd48bba42a7e"
      },
      "type": "object"
    },
    "019fba9e-d802-7579-b24d-990830272e2a": {
      "name": "context",
      "schema": {
        "id": "019fba9e-d802-7bd5-9e25-b8e91fcc6fd4"
      },
      "type": "object"
    },
    "019fba9e-d803-75f0-9900-8237654a8a5e": {
      "name": "modifiers",
      "schema": {
        "id": "019fba9e-d803-7944-8412-024f2ad2d0d1"
      },
      "type": "object"
    }
  },
  "name": "BlobCompleteInput",
  "schemas": {
    "019fba9e-d801-7e54-b485-fd48bba42a7e": {
      "fields": {
        "019fba9e-d801-70a9-b9e9-fea81180f978": {
          "name": "ns",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-7bd5-9e25-b8e91fcc6fd4": {
      "fields": {
        "019fba9e-d801-7618-b8bd-1d30dfeaf96d": {
          "name": "session_id",
          "type": "string"
        }
      },
      "name": "context"
    },
    "019fba9e-d803-7944-8412-024f2ad2d0d1": {
      "fields": {
        "019fba9e-d801-71b9-bdf8-475cef08293c": {
          "name": "overwrite",
          "type": "string"
        }
      },
      "name": "modifiers"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7262-8fa8-2a7f5cee758a": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7c81-865d-ace65a49b0b6"
      },
      "type": "object"
    }
  },
  "name": "BlobMetaOutput",
  "schemas": {
    "019fba9e-d801-7c81-865d-ace65a49b0b6": {
      "fields": {
        "019fba9e-d801-76c9-89d5-437fc4973fbc": {
          "name": "key",
          "type": "string"
        },
        "019fba9e-d802-7623-81b4-08967c580662": {
          "name": "namespace_id",
          "type": "string"
        },
        "019fba9e-d803-7e96-a13b-35c62a61fdd3": {
          "name": "content_type",
          "type": "string"
        },
        "019fba9e-d804-7c47-8f13-d0602919755c": {
          "name": "size",
          "type": "integer"
        },
        "019fba9e-d805-76d1-a3ac-e4d3c667285c": {
          "name": "created_at",
          "type": "string"
        },
        "019fba9e-d806-79c1-a613-8550f640e1ca": {
          "name": "updated_at",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d807-790b-9092-d287b50827db": {
          "name": "custom",
          "schema": {
            "type": "string"
          },
          "type": "record"
        },
        "019fba9e-d808-7b2b-afa4-b50dc268cb4c": {
          "name": "etag",
          "type": "string"
        }
      },
      "name": "BlobMetaView"
    }
  },
  "version": "1.0.0"
}
```

---

### Report progress of a resumable blob upload

**`POST`** `/system/blobs/blob/progress/{ns}`

Report progress of a resumable blob upload

- **Handler:** `system:blobs:blob:progress`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7dcd-af60-4df18970897f": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7564-97c0-035b4f76002e"
      },
      "type": "object"
    },
    "019fba9e-d802-7d11-9ce0-d631e2ed465f": {
      "name": "modifiers",
      "schema": {
        "id": "019fba9e-d802-7fbc-a1df-966a4a21a60b"
      },
      "type": "object"
    }
  },
  "name": "BlobProgressInput",
  "schemas": {
    "019fba9e-d801-7564-97c0-035b4f76002e": {
      "fields": {
        "019fba9e-d801-79d7-a664-1fab744a7a71": {
          "name": "ns",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-7fbc-a1df-966a4a21a60b": {
      "fields": {
        "019fba9e-d801-7a56-809a-2b5e27024d11": {
          "name": "session_id",
          "type": "string"
        }
      },
      "name": "modifiers"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-74c2-9dec-0b5c3866211f": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-738f-8656-1cad86d1fbba"
      },
      "type": "object"
    }
  },
  "name": "UploadProgressOutput",
  "schemas": {
    "019fba9e-d801-738f-8656-1cad86d1fbba": {
      "fields": {
        "019fba9e-d801-77e1-b801-5b3b94c5b940": {
          "name": "total",
          "type": "integer"
        },
        "019fba9e-d802-7e14-8dc9-2d29a5b6f900": {
          "name": "ranges",
          "schema": {
            "id": "019fba9e-d802-7540-9c9f-a51d08b54af3"
          },
          "type": "array"
        },
        "019fba9e-d803-724e-b68d-11d475cf04cd": {
          "name": "block_size",
          "type": "integer"
        },
        "019fba9e-d804-7d37-bdc9-a5eb4b33931e": {
          "name": "expected_size",
          "type": "integer"
        }
      },
      "name": "UploadProgressDocument"
    },
    "019fba9e-d802-7540-9c9f-a51d08b54af3": {
      "fields": {
        "019fba9e-d801-7e2e-9ad5-c6771b7527be": {
          "name": "start",
          "type": "integer"
        },
        "019fba9e-d802-751a-8cab-71d8f81f2c99": {
          "name": "end",
          "type": "integer"
        }
      },
      "name": "ByteRange"
    }
  },
  "version": "1.0.0"
}
```

---

### Abort a resumable blob upload

**`POST`** `/system/blobs/blob/abort/{ns}`

Abort a resumable blob upload

- **Handler:** `system:blobs:blob:abort`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-76ae-a8f6-3842b2e888a8": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7bec-b56c-426752e24769"
      },
      "type": "object"
    },
    "019fba9e-d802-7290-af68-9e8703b18e62": {
      "name": "context",
      "schema": {
        "id": "019fba9e-d802-7cf1-874c-171182da2a80"
      },
      "type": "object"
    }
  },
  "name": "BlobAbortInput",
  "schemas": {
    "019fba9e-d801-7bec-b56c-426752e24769": {
      "fields": {
        "019fba9e-d801-7ee7-97d9-c3ac8c4feb13": {
          "name": "ns",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-7cf1-874c-171182da2a80": {
      "fields": {
        "019fba9e-d801-70a3-85c0-6c3d70981cd2": {
          "name": "session_id",
          "type": "string"
        }
      },
      "name": "context"
    }
  },
  "version": "1.0.0"
}
```

---

### Rename a blob key

**`PATCH`** `/system/blobs/blob/rename/{ns}/{key*}`

Rename a blob key

- **Handler:** `system:blobs:blob:rename`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7850-b4d4-d34552588403": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7892-abff-fc22d474c5f5"
      },
      "type": "object"
    },
    "019fba9e-d802-783e-8b2f-853db79ade27": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d802-7cc4-bd0a-a36769184470"
      },
      "type": "object"
    },
    "019fba9e-d803-739e-8f51-8d9918d998f4": {
      "name": "modifiers",
      "schema": {
        "id": "019fba9e-d803-7510-841f-16c5b4c7be9f"
      },
      "type": "object"
    }
  },
  "name": "BlobRenameInput",
  "schemas": {
    "019fba9e-d801-7892-abff-fc22d474c5f5": {
      "fields": {
        "019fba9e-d801-771c-b921-070f679e7fb4": {
          "name": "ns",
          "type": "string"
        },
        "019fba9e-d802-7725-9721-9ef231ddf0e5": {
          "name": "key",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-7cc4-bd0a-a36769184470": {
      "fields": {
        "019fba9e-d801-78c0-80ed-2fa8cae848f2": {
          "name": "new_key",
          "type": "string"
        }
      },
      "name": "payload"
    },
    "019fba9e-d803-7510-841f-16c5b4c7be9f": {
      "fields": {
        "019fba9e-d801-74d9-ac5c-3304c8b4e2a8": {
          "name": "overwrite",
          "type": "string"
        }
      },
      "name": "modifiers"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7262-8fa8-2a7f5cee758a": {
      "name": "document",
      "schema": {
        "id": "019fba9e-d801-7c81-865d-ace65a49b0b6"
      },
      "type": "object"
    }
  },
  "name": "BlobMetaOutput",
  "schemas": {
    "019fba9e-d801-7c81-865d-ace65a49b0b6": {
      "fields": {
        "019fba9e-d801-76c9-89d5-437fc4973fbc": {
          "name": "key",
          "type": "string"
        },
        "019fba9e-d802-7623-81b4-08967c580662": {
          "name": "namespace_id",
          "type": "string"
        },
        "019fba9e-d803-7e96-a13b-35c62a61fdd3": {
          "name": "content_type",
          "type": "string"
        },
        "019fba9e-d804-7c47-8f13-d0602919755c": {
          "name": "size",
          "type": "integer"
        },
        "019fba9e-d805-76d1-a3ac-e4d3c667285c": {
          "name": "created_at",
          "type": "string"
        },
        "019fba9e-d806-79c1-a613-8550f640e1ca": {
          "name": "updated_at",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d807-790b-9092-d287b50827db": {
          "name": "custom",
          "schema": {
            "type": "string"
          },
          "type": "record"
        },
        "019fba9e-d808-7b2b-afa4-b50dc268cb4c": {
          "name": "etag",
          "type": "string"
        }
      },
      "name": "BlobMetaView"
    }
  },
  "version": "1.0.0"
}
```

---
