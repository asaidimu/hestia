# API Keys API

## key

### List own API keys

**`GET`** `/system/apikeys/key/list`

List own API keys

- **Handler:** `system:apikeys:key:list`

#### Request Body

```json
{
  "name": "APIKeyListInput",
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7051-83ab-d9398d4b9fb9": {
      "name": "cs",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-7c79-8568-c9e703ea8bcd"
      },
      "type": "object"
    },
    "019fba9e-d802-77e4-ba34-be268aeff31d": {
      "name": "c",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d806-7f92-b94f-b3898f09d30d"
      },
      "type": "object"
    },
    "019fba9e-d803-7884-844b-696dcf021431": {
      "name": "ctx",
      "type": "unknown"
    },
    "019fba9e-d804-7380-8af5-a853585a96dc": {
      "name": "pool",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d812-7e24-a721-9b51989c0aa2"
      },
      "type": "object"
    },
    "019fba9e-d805-74aa-8478-c3ce2a87b88a": {
      "name": "prefix",
      "schema": {
        "type": "integer"
      },
      "type": "array"
    },
    "019fba9e-d806-7641-bc2c-99405dde66cf": {
      "name": "slot_idx",
      "type": "integer"
    },
    "019fba9e-d807-79a7-ac07-a5cda5988e99": {
      "name": "record",
      "type": "record"
    },
    "019fba9e-d808-7ce7-9a02-57a2814f2c89": {
      "name": "effective_schema",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d814-7b7b-abeb-9b2cc3874423"
      },
      "type": "object"
    },
    "019fba9e-d809-7d0c-92a8-dcd98e977315": {
      "name": "opts",
      "schema": {
        "type": "unknown"
      },
      "type": "array"
    }
  },
  "name": "Document",
  "schemas": {
    "019fba9e-d801-7c79-8568-c9e703ea8bcd": {
      "fields": {
        "019fba9e-d801-70eb-ac69-e0dfd40aba7d": {
          "name": "descriptors",
          "schema": {
            "type": "integer"
          },
          "type": "array"
        },
        "019fba9e-d802-782e-81f3-ee30f9c05dab": {
          "name": "fields_meta",
          "schema": {
            "id": "019fba9e-d802-792f-b95a-bb508d0e3e2e"
          },
          "type": "array"
        },
        "019fba9e-d803-75bb-8a6c-3512c225afca": {
          "name": "schemas",
          "schema": {
            "id": "019fba9e-d804-7f56-901c-055b8fc5d6d0"
          },
          "type": "array"
        },
        "019fba9e-d804-7434-a274-0a6ee0514f42": {
          "name": "schemas_meta",
          "schema": {
            "id": "019fba9e-d805-732a-a2ff-262abe38c020"
          },
          "type": "array"
        },
        "019fba9e-d805-7c78-b16b-eef31d79b826": {
          "name": "defaults",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d806-7f92-b94f-b3898f09d30d"
          },
          "type": "object"
        },
        "019fba9e-d806-73bf-964a-6fc05d39a04a": {
          "name": "enums",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d806-7f92-b94f-b3898f09d30d"
          },
          "type": "object"
        },
        "019fba9e-d807-78be-a583-27ee14ee3b62": {
          "name": "variants",
          "schema": {
            "type": "unknown"
          },
          "type": "record"
        },
        "019fba9e-d808-787b-bcce-a2db2cc65222": {
          "name": "constraints",
          "schema": {
            "id": "019fba9e-d807-7fdf-81c5-f619ae66e040"
          },
          "type": "array"
        },
        "019fba9e-d809-7fd6-aad0-d7efd26a7af5": {
          "name": "indexes",
          "schema": {
            "id": "019fba9e-d80a-79a2-b16f-2d33b1f3bba6"
          },
          "type": "record"
        },
        "019fba9e-d80a-7177-ac4e-4bd42b5aacc4": {
          "name": "field_types",
          "type": "bytes"
        },
        "019fba9e-d80b-7d6c-a44b-e31fa3652451": {
          "name": "local_offsets",
          "schema": {
            "type": "integer"
          },
          "type": "array"
        },
        "019fba9e-d80c-7e65-aee8-45ec1a5146fc": {
          "name": "schema_constraints",
          "schema": {
            "type": "unknown"
          },
          "type": "array"
        },
        "019fba9e-d80d-771c-8787-946138ed9f97": {
          "name": "field_ref_constraints",
          "schema": {
            "type": "unknown"
          },
          "type": "record"
        },
        "019fba9e-d80e-748e-8e30-34eb05eb842d": {
          "name": "addr_mu",
          "schema": {
            "id": "019fba9e-d80c-700f-bc3a-cc42f9742213"
          },
          "type": "object"
        },
        "019fba9e-d80f-72cb-ae84-5677d50acc89": {
          "name": "addr_cache",
          "schema": {
            "type": "unknown"
          },
          "type": "record"
        },
        "019fba9e-d810-7897-8a58-d1f1b8210d90": {
          "name": "path_by_addr",
          "schema": {
            "type": "unknown"
          },
          "type": "record"
        },
        "019fba9e-d811-79d3-8a6d-1be350db0f5e": {
          "name": "name_by_addr",
          "schema": {
            "type": "string"
          },
          "type": "record"
        }
      },
      "name": "CompiledSchema"
    },
    "019fba9e-d802-792f-b95a-bb508d0e3e2e": {
      "fields": {
        "019fba9e-d801-7ffa-ad3b-22126c4bf68e": {
          "name": "id",
          "type": "string"
        },
        "019fba9e-d802-7d0e-b08a-04d779832dfc": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d803-755a-8db3-3e5eb32316ed": {
          "name": "path",
          "type": "string"
        },
        "019fba9e-d804-77f3-9ded-a2c9dfdbc181": {
          "name": "parts",
          "schema": {
            "type": "string"
          },
          "type": "array"
        },
        "019fba9e-d805-780e-8195-9bc487eb84e3": {
          "name": "description",
          "type": "string"
        },
        "019fba9e-d806-7270-916b-89f8be466f99": {
          "name": "metadata",
          "type": "record"
        },
        "019fba9e-d807-7093-b4e7-b68442c0d758": {
          "name": "default",
          "schema": {
            "id": "019fba9e-d803-72a0-ae3d-63cfa39caaed"
          },
          "type": "object"
        }
      },
      "name": "FieldMeta"
    },
    "019fba9e-d803-72a0-ae3d-63cfa39caaed": {
      "fields": {
        "019fba9e-d801-7350-9c81-ec143560a0f6": {
          "name": "kind",
          "type": "integer"
        },
        "019fba9e-d802-7202-a7c6-325596cb478a": {
          "name": "value",
          "type": "unknown"
        }
      },
      "name": "LiteralValue"
    },
    "019fba9e-d804-7f56-901c-055b8fc5d6d0": {
      "fields": {
        "019fba9e-d801-7f47-9363-464e3baf4e7b": {
          "name": "field_start",
          "type": "integer"
        },
        "019fba9e-d802-79f1-99a8-2363be654d5b": {
          "name": "field_count",
          "type": "integer"
        },
        "019fba9e-d803-77d3-85a7-222f0da392f5": {
          "name": "footprint",
          "type": "integer"
        }
      },
      "name": "SchemaSlot"
    },
    "019fba9e-d805-732a-a2ff-262abe38c020": {
      "fields": {
        "019fba9e-d801-7cd3-ba1f-96b23b27a242": {
          "name": "id",
          "type": "string"
        },
        "019fba9e-d802-78c9-8fce-945ce40dce8f": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d803-7c67-bf8f-3c19eaf30096": {
          "name": "description",
          "type": "string"
        },
        "019fba9e-d804-7809-8ebd-aed5fc5eba8b": {
          "name": "metadata",
          "type": "record"
        }
      },
      "name": "SchemaMeta"
    },
    "019fba9e-d806-7f92-b94f-b3898f09d30d": {
      "fields": {
        "019fba9e-d801-755e-ac13-7b88eb9be286": {
          "name": "data",
          "type": "unknown"
        },
        "019fba9e-d802-7c88-a331-3238cf9869d6": {
          "name": "positions",
          "schema": {
            "type": "integer"
          },
          "type": "record"
        },
        "019fba9e-d803-7d4f-a2d8-cfedbbbd8c9b": {
          "name": "holes",
          "schema": {
            "type": "integer"
          },
          "type": "array"
        },
        "019fba9e-d804-71e6-8ad2-e36dba6c8748": {
          "name": "backing",
          "type": "bytes"
        },
        "019fba9e-d805-7c42-9411-91f1c27fa2d0": {
          "name": "ref",
          "type": "unknown"
        }
      },
      "name": "DataContainer"
    },
    "019fba9e-d807-7fdf-81c5-f619ae66e040": {
      "fields": {
        "019fba9e-d801-781d-94a6-e1d9e9ffa3b4": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-74b4-8c84-1cad29ee44d1": {
          "name": "scope",
          "type": "integer"
        },
        "019fba9e-d803-78d2-be31-edcbbe4497ce": {
          "name": "rule",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d808-7e0f-bb62-d05dd24069b3"
          },
          "type": "object"
        },
        "019fba9e-d804-7506-a72d-6a7a2e099f09": {
          "name": "group",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d809-791e-ba77-40ef8c94911b"
          },
          "type": "object"
        },
        "019fba9e-d805-7da5-8c91-9338dd33e240": {
          "name": "abs_field_paths",
          "schema": {
            "type": "string"
          },
          "type": "array"
        },
        "019fba9e-d806-7b98-b876-0b627446579e": {
          "name": "abs_field_parts",
          "schema": {
            "type": "unknown"
          },
          "type": "array"
        },
        "019fba9e-d807-7b82-9ded-9759758edfa8": {
          "name": "rel_field_paths",
          "schema": {
            "type": "string"
          },
          "type": "array"
        },
        "019fba9e-d808-7631-8d2f-a1c9585700e7": {
          "name": "rel_field_parts",
          "schema": {
            "type": "unknown"
          },
          "type": "array"
        }
      },
      "name": "ResolvedConstraint"
    },
    "019fba9e-d808-7e0f-bb62-d05dd24069b3": {
      "fields": {
        "019fba9e-d801-7f22-89c5-2cbc3954792b": {
          "name": "predicate",
          "type": "string"
        },
        "019fba9e-d802-7264-b660-10b98eae83f8": {
          "name": "fields",
          "schema": {
            "type": "string"
          },
          "type": "array"
        },
        "019fba9e-d803-7624-bf1c-801c2f0ff99e": {
          "name": "parameters",
          "schema": {
            "id": "019fba9e-d803-72a0-ae3d-63cfa39caaed"
          },
          "type": "object"
        }
      },
      "name": "ResolvedConstraintRule"
    },
    "019fba9e-d809-791e-ba77-40ef8c94911b": {
      "fields": {
        "019fba9e-d801-711b-8d84-6ffe9f65e615": {
          "name": "operator",
          "type": "integer"
        },
        "019fba9e-d802-7f8c-b1f3-432422c448e5": {
          "name": "members",
          "schema": {
            "id": "019fba9e-d807-7fdf-81c5-f619ae66e040"
          },
          "type": "array"
        },
        "019fba9e-d803-74c6-b279-c476b92e1318": {
          "name": "required_field_paths",
          "schema": {
            "type": "string"
          },
          "type": "array"
        },
        "019fba9e-d804-704e-b47d-a12f2b761984": {
          "name": "required_field_parts",
          "schema": {
            "type": "unknown"
          },
          "type": "array"
        }
      },
      "name": "ResolvedConstraintGroup"
    },
    "019fba9e-d80a-79a2-b16f-2d33b1f3bba6": {
      "fields": {
        "019fba9e-d801-7a3f-94bb-779734528276": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-793d-9ce3-f721b15758b5": {
          "name": "description",
          "type": "string"
        },
        "019fba9e-d803-7a8e-a788-b872810556e7": {
          "name": "order",
          "type": "string"
        },
        "019fba9e-d804-7e85-b482-d4767f6ea599": {
          "name": "condition",
          "schema": {
            "id": "019fba9e-d80b-7b50-b476-19de6062ab65"
          },
          "type": "object"
        },
        "019fba9e-d805-7db9-9691-c9dd6286b8ab": {
          "name": "fields",
          "schema": {
            "type": "string"
          },
          "type": "array"
        },
        "019fba9e-d806-7b9e-adcf-679d08ca6223": {
          "name": "type",
          "type": "integer"
        },
        "019fba9e-d807-7fa3-b913-c5170437fcdc": {
          "name": "unique",
          "type": "boolean"
        }
      },
      "name": "Index"
    },
    "019fba9e-d80b-7b50-b476-19de6062ab65": {
      "fields": {
        "019fba9e-d801-70bc-b4ab-09bb87336afd": {
          "name": "kind",
          "type": "integer"
        },
        "019fba9e-d802-78a7-930b-b5598bbf5be3": {
          "name": "payload",
          "type": "unknown"
        }
      },
      "name": "IndexConditionUnion"
    },
    "019fba9e-d80c-700f-bc3a-cc42f9742213": {
      "fields": {
        "019fba9e-d801-7633-95f4-1401d98962da": {
          "name": "w",
          "schema": {
            "id": "019fba9e-d80d-7fea-8f72-3211ec47cd29"
          },
          "type": "object"
        },
        "019fba9e-d802-7ef3-b960-9c592cc7ea15": {
          "name": "writer_sem",
          "type": "integer"
        },
        "019fba9e-d803-7735-ab01-0ee153b5c88e": {
          "name": "reader_sem",
          "type": "integer"
        },
        "019fba9e-d804-7394-8b21-d2b6cbc48abf": {
          "name": "reader_count",
          "schema": {
            "id": "019fba9e-d810-7ae5-ab22-75a2fb537f9e"
          },
          "type": "object"
        },
        "019fba9e-d805-74f1-a8e0-98abd9644dd7": {
          "name": "reader_wait",
          "schema": {
            "id": "019fba9e-d810-7ae5-ab22-75a2fb537f9e"
          },
          "type": "object"
        }
      },
      "name": "RWMutex"
    },
    "019fba9e-d80d-7fea-8f72-3211ec47cd29": {
      "fields": {
        "019fba9e-d801-7c91-990e-f06df99fff11": {
          "name": "_",
          "schema": {
            "id": "019fba9e-d80e-7d63-9cc0-02b3d8d6d890"
          },
          "type": "object"
        },
        "019fba9e-d802-7fc0-aa01-964172f5e716": {
          "name": "mu",
          "schema": {
            "id": "019fba9e-d80f-7f34-8e26-712e42932324"
          },
          "type": "object"
        }
      },
      "name": "Mutex"
    },
    "019fba9e-d80e-7d63-9cc0-02b3d8d6d890": {
      "name": "noCopy"
    },
    "019fba9e-d80f-7f34-8e26-712e42932324": {
      "fields": {
        "019fba9e-d801-7778-aa18-7b602fe13b74": {
          "name": "state",
          "type": "integer"
        },
        "019fba9e-d802-7e08-ae01-b7011342339e": {
          "name": "sema",
          "type": "integer"
        }
      },
      "name": "Mutex"
    },
    "019fba9e-d810-7ae5-ab22-75a2fb537f9e": {
      "fields": {
        "019fba9e-d801-7300-9656-6efb16ee3852": {
          "name": "_",
          "schema": {
            "id": "019fba9e-d811-77c7-a450-241382584fd6"
          },
          "type": "object"
        },
        "019fba9e-d802-7cb9-9483-998bef7c2e8c": {
          "name": "v",
          "type": "integer"
        }
      },
      "name": "Int32"
    },
    "019fba9e-d811-77c7-a450-241382584fd6": {
      "name": "noCopy"
    },
    "019fba9e-d812-7e24-a721-9b51989c0aa2": {
      "fields": {
        "019fba9e-d801-7342-9bfc-dda40d845d8a": {
          "name": "pool",
          "schema": {
            "id": "019fba9e-d813-7211-9f7f-98029a005ec8"
          },
          "type": "object"
        }
      },
      "name": "Pool"
    },
    "019fba9e-d813-7211-9f7f-98029a005ec8": {
      "fields": {
        "019fba9e-d801-7aa7-ac77-b793e063149c": {
          "name": "no_copy",
          "schema": {
            "id": "019fba9e-d80e-7d63-9cc0-02b3d8d6d890"
          },
          "type": "object"
        },
        "019fba9e-d802-7472-b5dd-833a80ae23c7": {
          "name": "local",
          "type": "unknown"
        },
        "019fba9e-d803-7177-85c2-5cb4168eb714": {
          "name": "local_size",
          "type": "unknown"
        },
        "019fba9e-d804-727d-b4f9-2698124b2532": {
          "name": "victim",
          "type": "unknown"
        },
        "019fba9e-d805-77b2-93cd-24d4a4f5a3cb": {
          "name": "victim_size",
          "type": "unknown"
        },
        "019fba9e-d806-77d3-a6a5-802d19da8b02": {
          "name": "new",
          "type": "unknown"
        }
      },
      "name": "Pool"
    },
    "019fba9e-d814-7b7b-abeb-9b2cc3874423": {
      "fields": {
        "019fba9e-d801-73fb-806a-47c6cd1ba1de": {
          "name": "version",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d815-735a-982a-8c98c80cf54a"
          },
          "type": "object"
        },
        "019fba9e-d802-7617-bb58-6e2b57cdb9ce": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d803-7b64-82ce-a01ced56a88c": {
          "name": "description",
          "type": "string"
        },
        "019fba9e-d804-7149-908d-683c1a2a8bdc": {
          "name": "fields",
          "schema": {
            "id": "019fba9e-d816-7117-a164-4477c4fffa97"
          },
          "type": "record"
        },
        "019fba9e-d805-799b-98a2-c4ffb9317739": {
          "name": "indexes",
          "schema": {
            "id": "019fba9e-d80a-79a2-b16f-2d33b1f3bba6"
          },
          "type": "record"
        },
        "019fba9e-d806-7ca2-bc0b-4130638bd209": {
          "name": "constraints",
          "schema": {
            "id": "019fba9e-d818-7d1a-a5d3-acd2fbd2ba67"
          },
          "type": "record"
        },
        "019fba9e-d807-7941-b9f5-69375a88eb75": {
          "name": "metadata",
          "type": "record"
        },
        "019fba9e-d808-72cf-bc53-0dc3d9a0c459": {
          "name": "schemas",
          "schema": {
            "id": "019fba9e-d819-75b5-82b7-43f357540864"
          },
          "type": "record"
        }
      },
      "name": "Schema"
    },
    "019fba9e-d815-735a-982a-8c98c80cf54a": {
      "fields": {
        "019fba9e-d801-7f59-bd58-0a9144af4519": {
          "name": "major",
          "type": "integer"
        },
        "019fba9e-d802-7ce2-ac09-d1a38625fc7e": {
          "name": "minor",
          "type": "integer"
        },
        "019fba9e-d803-7bd3-84fc-d907141daf39": {
          "name": "patch",
          "type": "integer"
        },
        "019fba9e-d804-7750-94f1-c0db952d5c2b": {
          "name": "tag_type",
          "type": "integer"
        },
        "019fba9e-d805-71e9-b7e2-5a6a00bf9633": {
          "name": "tag_version",
          "type": "integer"
        }
      },
      "name": "Version"
    },
    "019fba9e-d816-7117-a164-4477c4fffa97": {
      "fields": {
        "019fba9e-d801-7e1d-92c4-e8dd41c42ea5": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-7b28-b488-b45ca26da46c": {
          "name": "description",
          "type": "string"
        },
        "019fba9e-d803-7466-bd1f-65dbb5fafd96": {
          "name": "required",
          "type": "boolean"
        },
        "019fba9e-d804-7dd9-b1ee-0a4df77feace": {
          "name": "deprecated",
          "type": "boolean"
        },
        "019fba9e-d805-755e-b6b4-72d09eca0a9e": {
          "name": "unique",
          "type": "boolean"
        },
        "019fba9e-d806-7f79-be5d-493abaf0edae": {
          "name": "nullable",
          "nullable": true,
          "type": "boolean"
        },
        "019fba9e-d807-7c87-8636-99fff296d062": {
          "name": "metadata",
          "type": "record"
        },
        "019fba9e-d808-788c-9592-327359d4b931": {
          "name": "default",
          "schema": {
            "id": "019fba9e-d803-72a0-ae3d-63cfa39caaed"
          },
          "type": "object"
        },
        "019fba9e-d809-7835-be64-26a0fa7b65fd": {
          "name": "schema",
          "schema": {
            "id": "019fba9e-d817-7bb2-9247-aca7c82c01bb"
          },
          "type": "object"
        },
        "019fba9e-d80a-798a-8d35-4537a0cc00ba": {
          "name": "type",
          "type": "integer"
        }
      },
      "name": "Field"
    },
    "019fba9e-d817-7bb2-9247-aca7c82c01bb": {
      "fields": {
        "019fba9e-d801-716e-950a-d8cb1c84a637": {
          "name": "kind",
          "type": "integer"
        },
        "019fba9e-d802-7fda-9de9-7233bc938a99": {
          "name": "payload",
          "type": "unknown"
        }
      },
      "name": "FieldSchemaReference"
    },
    "019fba9e-d818-7d1a-a5d3-acd2fbd2ba67": {
      "fields": {
        "019fba9e-d801-7dce-9063-1ce9c28428f0": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-72c4-8b28-2352090f6a55": {
          "name": "description",
          "type": "string"
        },
        "019fba9e-d803-7ba5-8ac9-96ecffb3f01a": {
          "name": "kind",
          "type": "integer"
        },
        "019fba9e-d804-7148-a2ca-aeb070e3ba89": {
          "name": "payload",
          "type": "unknown"
        }
      },
      "name": "Constraint"
    },
    "019fba9e-d819-75b5-82b7-43f357540864": {
      "fields": {
        "019fba9e-d801-7675-bdde-5e66bdf4aec4": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-7a20-bcb5-5684b08dc35d": {
          "name": "description",
          "type": "string"
        },
        "019fba9e-d803-7e4e-bf25-20377973a5d8": {
          "name": "fields",
          "schema": {
            "id": "019fba9e-d816-7117-a164-4477c4fffa97"
          },
          "type": "record"
        },
        "019fba9e-d804-715a-9b7d-6d5d8c69fe3f": {
          "name": "indexes",
          "schema": {
            "id": "019fba9e-d80a-79a2-b16f-2d33b1f3bba6"
          },
          "type": "record"
        },
        "019fba9e-d805-73c3-9df7-ae123907fcd9": {
          "name": "constraints",
          "schema": {
            "id": "019fba9e-d818-7d1a-a5d3-acd2fbd2ba67"
          },
          "type": "record"
        },
        "019fba9e-d806-7b02-b26e-88e188bc9518": {
          "name": "metadata",
          "type": "record"
        },
        "019fba9e-d807-7fe1-8e72-f44afdd02bd0": {
          "name": "default",
          "schema": {
            "id": "019fba9e-d803-72a0-ae3d-63cfa39caaed"
          },
          "type": "object"
        },
        "019fba9e-d808-7ae6-8694-21a399c217e2": {
          "name": "schema",
          "schema": {
            "id": "019fba9e-d817-7bb2-9247-aca7c82c01bb"
          },
          "type": "object"
        },
        "019fba9e-d809-782e-b577-514712b64607": {
          "name": "type",
          "type": "integer"
        },
        "019fba9e-d80a-71fc-9b54-efbc040f0d0c": {
          "name": "values",
          "schema": {
            "id": "019fba9e-d803-72a0-ae3d-63cfa39caaed"
          },
          "type": "array"
        },
        "019fba9e-d80b-7f8c-9e2e-7d091f9511af": {
          "name": "concrete",
          "type": "boolean"
        }
      },
      "name": "NestedSchema"
    }
  },
  "version": "1.0.0"
}
```

---

### Get own API key details

**`GET`** `/system/apikeys/key/get/{key_id}`

Get own API key details

- **Handler:** `system:apikeys:key:get`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-73ad-a9ce-364d5dac8b44": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7f8f-a3c1-e2a8f4b6460e"
      },
      "type": "object"
    }
  },
  "name": "APIKeyGetInput",
  "schemas": {
    "019fba9e-d801-7f8f-a3c1-e2a8f4b6460e": {
      "fields": {
        "019fba9e-d801-70a9-bffa-b2c7ab930420": {
          "name": "key_id",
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
    "019fba9e-d801-7a22-87eb-154a34c05840": {
      "name": "parent",
      "type": "unknown"
    },
    "019fba9e-d802-7de8-b7f3-f7655c876ca1": {
      "name": "operations",
      "schema": {
        "type": "string"
      },
      "type": "array"
    },
    "019fba9e-d803-7764-b13c-c96dcd911006": {
      "name": "name",
      "required": true,
      "type": "string"
    },
    "019fba9e-d804-7623-8672-ccc31100de19": {
      "name": "userId",
      "required": true,
      "type": "string"
    },
    "019fba9e-d805-7ba1-836a-4fbdb8fe5d40": {
      "name": "prefix",
      "required": true,
      "type": "string"
    },
    "019fba9e-d806-71ea-b843-b8587e75db1a": {
      "name": "_id_",
      "required": true,
      "type": "string"
    },
    "019fba9e-d807-7b94-97e5-103d5a61954c": {
      "name": "hash",
      "required": true,
      "type": "string"
    },
    "019fba9e-d808-70fc-ba40-8c1fdceb7a23": {
      "name": "expiry",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d809-70e6-95b1-6ff3935b9898": {
      "name": "limits",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-74b4-ab32-e1d3cb67b44c"
      },
      "type": "object"
    },
    "019fba9e-d80a-7131-a3f4-0cc402126160": {
      "name": "last_used",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80b-70ff-ad74-93ece8632b8a": {
      "name": "ip",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d802-794f-8fae-97d07df8bfd1"
      },
      "type": "object"
    },
    "019fba9e-d80c-76bb-aa60-91880785d392": {
      "name": "environment",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80d-7d57-a9e6-0d34dc957917": {
      "name": "status",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80e-7eb4-962b-356fec579429": {
      "name": "usage",
      "nullable": true,
      "type": "integer"
    },
    "019fba9e-d80f-72b9-8b87-ce6379e3dace": {
      "name": "_metadata_",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d803-739e-bcbe-c7908a89c85d"
      },
      "type": "object"
    }
  },
  "name": "SystemAPIKey",
  "schemas": {
    "019fba9e-d801-74b4-ab32-e1d3cb67b44c": {
      "fields": {
        "019fba9e-d801-7150-a589-b347632a8043": {
          "name": "rph",
          "nullable": true,
          "type": "integer"
        },
        "019fba9e-d802-778e-b4f0-62b877fac805": {
          "name": "rpm",
          "nullable": true,
          "type": "integer"
        }
      },
      "name": "Limits"
    },
    "019fba9e-d802-794f-8fae-97d07df8bfd1": {
      "fields": {
        "019fba9e-d801-7b76-8214-1b77c1bb4f90": {
          "name": "whitelist",
          "schema": {
            "type": "string"
          },
          "type": "array"
        }
      },
      "name": "IPConfig"
    },
    "019fba9e-d803-739e-bcbe-c7908a89c85d": {
      "fields": {
        "019fba9e-d801-7dd1-8346-e37351f99ea6": {
          "name": "checksum",
          "required": true,
          "type": "string"
        },
        "019fba9e-d802-7247-93d0-a68929f14ad2": {
          "name": "created",
          "required": true,
          "type": "string"
        },
        "019fba9e-d803-73eb-a889-45fd29625ce1": {
          "name": "updated",
          "required": true,
          "type": "string"
        },
        "019fba9e-d804-72ea-a911-9a71da24193d": {
          "name": "signature",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d805-7bb1-99d2-d37298f94549": {
          "name": "trace_id",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d806-7e98-82b8-18e9595ef0ed": {
          "name": "version",
          "required": true,
          "type": "number"
        }
      },
      "name": "SystemAPIKeyMetadata"
    }
  },
  "version": "1.0.0"
}
```

---

### Create a new API key

**`POST`** `/system/apikeys/key/create`

Create a new API key

- **Handler:** `system:apikeys:key:create`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-71a2-86f7-01b4eda38e31": {
      "name": "payload",
      "required": true,
      "schema": {
        "id": "019fba9e-d801-7339-8b9f-249edf42fb1c"
      },
      "type": "object"
    }
  },
  "name": "APIKeyCreate",
  "schemas": {
    "019fba9e-d801-7339-8b9f-249edf42fb1c": {
      "fields": {
        "019fba9e-d801-7e59-b196-81a6f4d7e662": {
          "name": "operations",
          "schema": {
            "type": "string"
          },
          "type": "array"
        },
        "019fba9e-d802-7ce8-99f5-c36056d3a460": {
          "name": "name",
          "required": true,
          "type": "string"
        },
        "019fba9e-d803-76af-9a9b-8fdd93d6ab1d": {
          "name": "environment",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d804-7366-b50c-b0bd7fda2528": {
          "name": "expiry",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d805-7ad7-86bc-3dc731e070eb": {
          "name": "ip",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d802-794f-8fae-97d07df8bfd1"
          },
          "type": "object"
        },
        "019fba9e-d806-7f79-969f-1f967446bab2": {
          "name": "limits",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d803-74b4-ab32-e1d3cb67b44c"
          },
          "type": "object"
        }
      },
      "name": "payload"
    },
    "019fba9e-d802-794f-8fae-97d07df8bfd1": {
      "fields": {
        "019fba9e-d801-7b76-8214-1b77c1bb4f90": {
          "name": "whitelist",
          "schema": {
            "type": "string"
          },
          "type": "array"
        }
      },
      "name": "IPConfig"
    },
    "019fba9e-d803-74b4-ab32-e1d3cb67b44c": {
      "fields": {
        "019fba9e-d801-7fcc-9040-7d78bd4b4a45": {
          "name": "rph",
          "nullable": true,
          "type": "integer"
        },
        "019fba9e-d802-7102-a8f5-dc5105450856": {
          "name": "rpm",
          "nullable": true,
          "type": "integer"
        }
      },
      "name": "Limits"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7a0f-bcca-a8b8d22b4acc": {
      "name": "operations",
      "schema": {
        "type": "string"
      },
      "type": "array"
    },
    "019fba9e-d802-7bb1-8213-45fe90e58725": {
      "name": "name",
      "required": true,
      "type": "string"
    },
    "019fba9e-d803-7bea-b0d2-2747c725e0c3": {
      "name": "userId",
      "required": true,
      "type": "string"
    },
    "019fba9e-d804-7fd1-960b-f580481e6d88": {
      "name": "prefix",
      "required": true,
      "type": "string"
    },
    "019fba9e-d805-7615-aaae-49871b3f6568": {
      "name": "_id_",
      "required": true,
      "type": "string"
    },
    "019fba9e-d806-7552-b9fa-c21f17821554": {
      "name": "expiry",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d807-763b-9746-6f5df12cfc23": {
      "name": "limits",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-74b4-ab32-e1d3cb67b44c"
      },
      "type": "object"
    },
    "019fba9e-d808-75cb-81b3-778e0718194b": {
      "name": "last_used",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d809-7132-b91a-e55e32b9dd48": {
      "name": "ip",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d802-794f-8fae-97d07df8bfd1"
      },
      "type": "object"
    },
    "019fba9e-d80a-7fdc-b02c-4454a96d9ef3": {
      "name": "environment",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80b-7aa5-a9e0-897bdba74ef2": {
      "name": "status",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80c-7b92-a172-2bbd0fa2aa4a": {
      "name": "usage",
      "nullable": true,
      "type": "integer"
    },
    "019fba9e-d80d-777a-b40d-8e4c9ec91a53": {
      "name": "_metadata_",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d803-739e-bcbe-c7908a89c85d"
      },
      "type": "object"
    },
    "019fba9e-d80e-74d5-8e08-1428325d79d2": {
      "name": "key",
      "type": "string"
    }
  },
  "name": "APIKeyCreatedOutput",
  "schemas": {
    "019fba9e-d801-74b4-ab32-e1d3cb67b44c": {
      "fields": {
        "019fba9e-d801-7150-a589-b347632a8043": {
          "name": "rph",
          "nullable": true,
          "type": "integer"
        },
        "019fba9e-d802-778e-b4f0-62b877fac805": {
          "name": "rpm",
          "nullable": true,
          "type": "integer"
        }
      },
      "name": "Limits"
    },
    "019fba9e-d802-794f-8fae-97d07df8bfd1": {
      "fields": {
        "019fba9e-d801-7b76-8214-1b77c1bb4f90": {
          "name": "whitelist",
          "schema": {
            "type": "string"
          },
          "type": "array"
        }
      },
      "name": "IPConfig"
    },
    "019fba9e-d803-739e-bcbe-c7908a89c85d": {
      "fields": {
        "019fba9e-d801-7dd1-8346-e37351f99ea6": {
          "name": "checksum",
          "required": true,
          "type": "string"
        },
        "019fba9e-d802-7247-93d0-a68929f14ad2": {
          "name": "created",
          "required": true,
          "type": "string"
        },
        "019fba9e-d803-73eb-a889-45fd29625ce1": {
          "name": "updated",
          "required": true,
          "type": "string"
        },
        "019fba9e-d804-72ea-a911-9a71da24193d": {
          "name": "signature",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d805-7bb1-99d2-d37298f94549": {
          "name": "trace_id",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d806-7e98-82b8-18e9595ef0ed": {
          "name": "version",
          "required": true,
          "type": "number"
        }
      },
      "name": "SystemAPIKeyMetadata"
    }
  },
  "version": "1.0.0"
}
```

---

### Update API key metadata

**`PATCH`** `/system/apikeys/key/update/{key_id}`

Update API key metadata

- **Handler:** `system:apikeys:key:update`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-79c4-aabe-97b67a3766fd": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d801-7253-bdbe-057139d0ebc3"
      },
      "type": "object"
    },
    "019fba9e-d802-7fa8-bb16-6151d2a125a8": {
      "name": "arguments",
      "required": true,
      "schema": {
        "id": "019fba9e-d802-7a17-ae95-1527a84707c0"
      },
      "type": "object"
    }
  },
  "name": "APIKeyUpdate",
  "schemas": {
    "019fba9e-d801-7253-bdbe-057139d0ebc3": {
      "fields": {
        "019fba9e-d801-7686-9fff-5f4499ae463a": {
          "name": "operations",
          "schema": {
            "type": "string"
          },
          "type": "array"
        },
        "019fba9e-d802-7d70-a958-ddf3ac2c0c48": {
          "name": "environment",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d803-7ad1-8d70-98bb4b3196b1": {
          "name": "expiry",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d804-7816-88ba-4ff5f5702c73": {
          "name": "ip",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d803-794f-8fae-97d07df8bfd1"
          },
          "type": "object"
        },
        "019fba9e-d805-7132-9e9c-237362aec5cb": {
          "name": "limits",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d804-74b4-ab32-e1d3cb67b44c"
          },
          "type": "object"
        },
        "019fba9e-d806-7ae9-861c-7a79a27b5df9": {
          "name": "name",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d807-783f-b915-e31369e4cc99": {
          "name": "status",
          "nullable": true,
          "type": "string"
        }
      },
      "name": "payload"
    },
    "019fba9e-d802-7a17-ae95-1527a84707c0": {
      "fields": {
        "019fba9e-d801-7788-af7f-f85db3bb1417": {
          "name": "key_id",
          "required": true,
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d803-794f-8fae-97d07df8bfd1": {
      "fields": {
        "019fba9e-d801-748e-b99b-7598045ec012": {
          "name": "whitelist",
          "schema": {
            "type": "string"
          },
          "type": "array"
        }
      },
      "name": "IPConfig"
    },
    "019fba9e-d804-74b4-ab32-e1d3cb67b44c": {
      "fields": {
        "019fba9e-d801-7378-a8f1-b87d655a00f1": {
          "name": "rph",
          "nullable": true,
          "type": "integer"
        },
        "019fba9e-d802-7e79-9c92-ac0e7f82ebe9": {
          "name": "rpm",
          "nullable": true,
          "type": "integer"
        }
      },
      "name": "Limits"
    }
  },
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7a22-87eb-154a34c05840": {
      "name": "parent",
      "type": "unknown"
    },
    "019fba9e-d802-7de8-b7f3-f7655c876ca1": {
      "name": "operations",
      "schema": {
        "type": "string"
      },
      "type": "array"
    },
    "019fba9e-d803-7764-b13c-c96dcd911006": {
      "name": "name",
      "required": true,
      "type": "string"
    },
    "019fba9e-d804-7623-8672-ccc31100de19": {
      "name": "userId",
      "required": true,
      "type": "string"
    },
    "019fba9e-d805-7ba1-836a-4fbdb8fe5d40": {
      "name": "prefix",
      "required": true,
      "type": "string"
    },
    "019fba9e-d806-71ea-b843-b8587e75db1a": {
      "name": "_id_",
      "required": true,
      "type": "string"
    },
    "019fba9e-d807-7b94-97e5-103d5a61954c": {
      "name": "hash",
      "required": true,
      "type": "string"
    },
    "019fba9e-d808-70fc-ba40-8c1fdceb7a23": {
      "name": "expiry",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d809-70e6-95b1-6ff3935b9898": {
      "name": "limits",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-74b4-ab32-e1d3cb67b44c"
      },
      "type": "object"
    },
    "019fba9e-d80a-7131-a3f4-0cc402126160": {
      "name": "last_used",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80b-70ff-ad74-93ece8632b8a": {
      "name": "ip",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d802-794f-8fae-97d07df8bfd1"
      },
      "type": "object"
    },
    "019fba9e-d80c-76bb-aa60-91880785d392": {
      "name": "environment",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80d-7d57-a9e6-0d34dc957917": {
      "name": "status",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80e-7eb4-962b-356fec579429": {
      "name": "usage",
      "nullable": true,
      "type": "integer"
    },
    "019fba9e-d80f-72b9-8b87-ce6379e3dace": {
      "name": "_metadata_",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d803-739e-bcbe-c7908a89c85d"
      },
      "type": "object"
    }
  },
  "name": "SystemAPIKey",
  "schemas": {
    "019fba9e-d801-74b4-ab32-e1d3cb67b44c": {
      "fields": {
        "019fba9e-d801-7150-a589-b347632a8043": {
          "name": "rph",
          "nullable": true,
          "type": "integer"
        },
        "019fba9e-d802-778e-b4f0-62b877fac805": {
          "name": "rpm",
          "nullable": true,
          "type": "integer"
        }
      },
      "name": "Limits"
    },
    "019fba9e-d802-794f-8fae-97d07df8bfd1": {
      "fields": {
        "019fba9e-d801-7b76-8214-1b77c1bb4f90": {
          "name": "whitelist",
          "schema": {
            "type": "string"
          },
          "type": "array"
        }
      },
      "name": "IPConfig"
    },
    "019fba9e-d803-739e-bcbe-c7908a89c85d": {
      "fields": {
        "019fba9e-d801-7dd1-8346-e37351f99ea6": {
          "name": "checksum",
          "required": true,
          "type": "string"
        },
        "019fba9e-d802-7247-93d0-a68929f14ad2": {
          "name": "created",
          "required": true,
          "type": "string"
        },
        "019fba9e-d803-73eb-a889-45fd29625ce1": {
          "name": "updated",
          "required": true,
          "type": "string"
        },
        "019fba9e-d804-72ea-a911-9a71da24193d": {
          "name": "signature",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d805-7bb1-99d2-d37298f94549": {
          "name": "trace_id",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d806-7e98-82b8-18e9595ef0ed": {
          "name": "version",
          "required": true,
          "type": "number"
        }
      },
      "name": "SystemAPIKeyMetadata"
    }
  },
  "version": "1.0.0"
}
```

---

### Delete an API key

**`DELETE`** `/system/apikeys/key/delete/{key_id}`

Delete an API key

- **Handler:** `system:apikeys:key:delete`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7c5e-a8ed-df9f5187ff88": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-71f1-b60d-10ee60f92be2"
      },
      "type": "object"
    }
  },
  "name": "APIKeyDeleteInput",
  "schemas": {
    "019fba9e-d801-71f1-b60d-10ee60f92be2": {
      "fields": {
        "019fba9e-d801-7614-bbd3-b1b7d92c7c0e": {
          "name": "key_id",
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

### Rotate API key material

**`POST`** `/system/apikeys/key/rotate/{key_id}`

Rotate API key material

- **Handler:** `system:apikeys:key:rotate`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7356-b5dd-eda73f4c435a": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7774-9b40-b5862e86f3fb"
      },
      "type": "object"
    }
  },
  "name": "APIKeyRotateInput",
  "schemas": {
    "019fba9e-d801-7774-9b40-b5862e86f3fb": {
      "fields": {
        "019fba9e-d801-7c41-a93c-9020a635ee82": {
          "name": "key_id",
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
    "019fba9e-d801-7a0f-bcca-a8b8d22b4acc": {
      "name": "operations",
      "schema": {
        "type": "string"
      },
      "type": "array"
    },
    "019fba9e-d802-7bb1-8213-45fe90e58725": {
      "name": "name",
      "required": true,
      "type": "string"
    },
    "019fba9e-d803-7bea-b0d2-2747c725e0c3": {
      "name": "userId",
      "required": true,
      "type": "string"
    },
    "019fba9e-d804-7fd1-960b-f580481e6d88": {
      "name": "prefix",
      "required": true,
      "type": "string"
    },
    "019fba9e-d805-7615-aaae-49871b3f6568": {
      "name": "_id_",
      "required": true,
      "type": "string"
    },
    "019fba9e-d806-7552-b9fa-c21f17821554": {
      "name": "expiry",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d807-763b-9746-6f5df12cfc23": {
      "name": "limits",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-74b4-ab32-e1d3cb67b44c"
      },
      "type": "object"
    },
    "019fba9e-d808-75cb-81b3-778e0718194b": {
      "name": "last_used",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d809-7132-b91a-e55e32b9dd48": {
      "name": "ip",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d802-794f-8fae-97d07df8bfd1"
      },
      "type": "object"
    },
    "019fba9e-d80a-7fdc-b02c-4454a96d9ef3": {
      "name": "environment",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80b-7aa5-a9e0-897bdba74ef2": {
      "name": "status",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80c-7b92-a172-2bbd0fa2aa4a": {
      "name": "usage",
      "nullable": true,
      "type": "integer"
    },
    "019fba9e-d80d-777a-b40d-8e4c9ec91a53": {
      "name": "_metadata_",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d803-739e-bcbe-c7908a89c85d"
      },
      "type": "object"
    },
    "019fba9e-d80e-74d5-8e08-1428325d79d2": {
      "name": "key",
      "type": "string"
    }
  },
  "name": "APIKeyCreatedOutput",
  "schemas": {
    "019fba9e-d801-74b4-ab32-e1d3cb67b44c": {
      "fields": {
        "019fba9e-d801-7150-a589-b347632a8043": {
          "name": "rph",
          "nullable": true,
          "type": "integer"
        },
        "019fba9e-d802-778e-b4f0-62b877fac805": {
          "name": "rpm",
          "nullable": true,
          "type": "integer"
        }
      },
      "name": "Limits"
    },
    "019fba9e-d802-794f-8fae-97d07df8bfd1": {
      "fields": {
        "019fba9e-d801-7b76-8214-1b77c1bb4f90": {
          "name": "whitelist",
          "schema": {
            "type": "string"
          },
          "type": "array"
        }
      },
      "name": "IPConfig"
    },
    "019fba9e-d803-739e-bcbe-c7908a89c85d": {
      "fields": {
        "019fba9e-d801-7dd1-8346-e37351f99ea6": {
          "name": "checksum",
          "required": true,
          "type": "string"
        },
        "019fba9e-d802-7247-93d0-a68929f14ad2": {
          "name": "created",
          "required": true,
          "type": "string"
        },
        "019fba9e-d803-73eb-a889-45fd29625ce1": {
          "name": "updated",
          "required": true,
          "type": "string"
        },
        "019fba9e-d804-72ea-a911-9a71da24193d": {
          "name": "signature",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d805-7bb1-99d2-d37298f94549": {
          "name": "trace_id",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d806-7e98-82b8-18e9595ef0ed": {
          "name": "version",
          "required": true,
          "type": "number"
        }
      },
      "name": "SystemAPIKeyMetadata"
    }
  },
  "version": "1.0.0"
}
```

---
