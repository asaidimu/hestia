# Policies API

## binding

### Get binding info

**`GET`** `/system/policies/binding/get/{name}`

Get binding info

- **Handler:** `system:policies:binding:get`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7ba0-aeb4-233317d0c4d9": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-786c-9db5-f6851086d54f"
      },
      "type": "object"
    }
  },
  "name": "PolicyBindingGetInput",
  "schemas": {
    "019fba9e-d801-786c-9db5-f6851086d54f": {
      "fields": {
        "019fba9e-d801-7f7c-9c9c-130d81b61ca6": {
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
    "019fba9e-d801-7edd-9180-10fde1e97ec1": {
      "name": "name",
      "type": "string"
    },
    "019fba9e-d802-765a-bec3-6075eaabe23a": {
      "name": "description",
      "type": "string"
    }
  },
  "name": "BindingView",
  "version": "1.0.0"
}
```

---

### List all bindings

**`GET`** `/system/policies/binding/list`

List all bindings

- **Handler:** `system:policies:binding:list`

#### Request Body

```json
{
  "name": "PolicyBindingListInput",
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7088-a839-696e676f0f56": {
      "name": "bindings",
      "schema": {
        "id": "019fba9e-d801-71ad-93ae-0ebe9e16fcf2"
      },
      "type": "array"
    }
  },
  "name": "BindingListDocument",
  "schemas": {
    "019fba9e-d801-71ad-93ae-0ebe9e16fcf2": {
      "fields": {
        "019fba9e-d801-7cca-b496-e9c29d15f6d7": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d802-7ea3-8c1c-a8a92d9b92e8": {
          "name": "description",
          "type": "string"
        }
      },
      "name": "BindingView"
    }
  },
  "version": "1.0.0"
}
```

---

## rule

### Validate a CEL rule expression

**`POST`** `/system/policies/rule/validate`

Validate a CEL rule expression

- **Handler:** `system:policies:rule:validate`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7188-8adf-1e66cb3711d8": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "PolicyValidateInput",
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7928-a0d7-769b135c497a": {
      "name": "valid",
      "type": "boolean"
    },
    "019fba9e-d802-76e1-8d1f-cd246dee6191": {
      "name": "result",
      "type": "boolean"
    },
    "019fba9e-d803-7535-83aa-f32d53ffba77": {
      "name": "error",
      "type": "string"
    }
  },
  "name": "PolicyValidateResult",
  "version": "1.0.0"
}
```

---

### List all rules

**`GET`** `/system/policies/rule/list`

List all rules

- **Handler:** `system:policies:rule:list`

#### Request Body

```json
{
  "name": "PolicyRuleListInput",
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7e33-9b9d-a069d2e5ecc9": {
      "name": "rules",
      "schema": {
        "id": "019fba9e-d801-7839-bc45-37cd1a110d7c"
      },
      "type": "array"
    }
  },
  "name": "RuleListDocument",
  "schemas": {
    "019fba9e-d801-7839-bc45-37cd1a110d7c": {
      "fields": {
        "019fba9e-d801-76fb-b750-d4c0e3a0df25": {
          "name": "id",
          "type": "string"
        },
        "019fba9e-d802-737f-8def-5f322fe7d63e": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d803-7fa3-bd47-4d6b9776dec4": {
          "name": "ruleType",
          "type": "string"
        },
        "019fba9e-d804-79fa-a26b-cb2efad5b6d1": {
          "name": "syntax",
          "type": "string"
        },
        "019fba9e-d805-756a-b77b-7833b1dcf8a9": {
          "name": "expression",
          "type": "string"
        },
        "019fba9e-d806-72f9-8be8-97aa283467bb": {
          "name": "rules",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d802-7c95-9593-0a4a8e714613"
          },
          "type": "object"
        },
        "019fba9e-d807-7988-8364-49c10e82081d": {
          "name": "description",
          "type": "string"
        },
        "019fba9e-d808-756e-a608-d2102440c111": {
          "name": "protected",
          "type": "boolean"
        }
      },
      "name": "PolicyRuleView"
    },
    "019fba9e-d802-7c95-9593-0a4a8e714613": {
      "fields": {
        "019fba9e-d801-76d8-a1aa-2dd4572711fb": {
          "name": "type",
          "type": "string"
        },
        "019fba9e-d802-7142-a098-37ecc643f217": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d803-7c1e-a721-86dec54cc1af": {
          "name": "expression",
          "type": "string"
        },
        "019fba9e-d804-733b-8bcd-5b78ca0e50bc": {
          "name": "operator",
          "type": "string"
        },
        "019fba9e-d805-7627-a381-26e16ef2d7e7": {
          "name": "conditions",
          "schema": {
            "id": "019fba9e-d802-7c95-9593-0a4a8e714613"
          },
          "type": "array"
        }
      },
      "name": "RuleNodeView"
    }
  },
  "version": "1.0.0"
}
```

---

### Get a policy rule

**`GET`** `/system/policies/rule/get/{name}`

Get a policy rule

- **Handler:** `system:policies:rule:get`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7d74-9f87-5348aef64564": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-71b3-bed5-9d9a0fb5fd75"
      },
      "type": "object"
    }
  },
  "name": "PolicyRuleGetInput",
  "schemas": {
    "019fba9e-d801-71b3-bed5-9d9a0fb5fd75": {
      "fields": {
        "019fba9e-d801-70b2-9d77-25605702efed": {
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
    "019fba9e-d801-7029-a1a4-a67e1ab3cdf5": {
      "name": "id",
      "type": "string"
    },
    "019fba9e-d802-77ed-8c58-de5621b21dc8": {
      "name": "name",
      "type": "string"
    },
    "019fba9e-d803-732d-afa9-4009d707d3bf": {
      "name": "ruleType",
      "type": "string"
    },
    "019fba9e-d804-70b9-9a1d-53d93e20f4ad": {
      "name": "syntax",
      "type": "string"
    },
    "019fba9e-d805-75e5-b8d4-93bd2b6da761": {
      "name": "expression",
      "type": "string"
    },
    "019fba9e-d806-7768-9c54-ad376a5f46a9": {
      "name": "rules",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-7c95-9593-0a4a8e714613"
      },
      "type": "object"
    },
    "019fba9e-d807-78a6-ae92-59961d639c06": {
      "name": "description",
      "type": "string"
    },
    "019fba9e-d808-76a0-8cdb-801f8edada60": {
      "name": "protected",
      "type": "boolean"
    }
  },
  "name": "PolicyRuleView",
  "schemas": {
    "019fba9e-d801-7c95-9593-0a4a8e714613": {
      "fields": {
        "019fba9e-d801-7261-a805-3b9ead83fff7": {
          "name": "type",
          "type": "string"
        },
        "019fba9e-d802-747b-9ec8-a8c5988de00c": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d803-74cc-bca9-ed429492d86b": {
          "name": "expression",
          "type": "string"
        },
        "019fba9e-d804-7bc2-bc5f-349f00157f17": {
          "name": "operator",
          "type": "string"
        },
        "019fba9e-d805-7db1-a78c-9d7373d8116c": {
          "name": "conditions",
          "schema": {
            "id": "019fba9e-d801-7c95-9593-0a4a8e714613"
          },
          "type": "array"
        }
      },
      "name": "RuleNodeView"
    }
  },
  "version": "1.0.0"
}
```

---

### Create a policy rule

**`POST`** `/system/policies/rule/create/{name}`

Create a policy rule

- **Handler:** `system:policies:rule:create`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7818-87c6-31f4ddaee8f6": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7d9f-a5c0-d69e9c6c5c73"
      },
      "type": "object"
    },
    "019fba9e-d802-7565-8519-2b4a524c785f": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "PolicyRuleCreateInput",
  "schemas": {
    "019fba9e-d801-7d9f-a5c0-d69e9c6c5c73": {
      "fields": {
        "019fba9e-d801-7e78-acdd-097a496f5f9c": {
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
    "019fba9e-d801-7029-a1a4-a67e1ab3cdf5": {
      "name": "id",
      "type": "string"
    },
    "019fba9e-d802-77ed-8c58-de5621b21dc8": {
      "name": "name",
      "type": "string"
    },
    "019fba9e-d803-732d-afa9-4009d707d3bf": {
      "name": "ruleType",
      "type": "string"
    },
    "019fba9e-d804-70b9-9a1d-53d93e20f4ad": {
      "name": "syntax",
      "type": "string"
    },
    "019fba9e-d805-75e5-b8d4-93bd2b6da761": {
      "name": "expression",
      "type": "string"
    },
    "019fba9e-d806-7768-9c54-ad376a5f46a9": {
      "name": "rules",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-7c95-9593-0a4a8e714613"
      },
      "type": "object"
    },
    "019fba9e-d807-78a6-ae92-59961d639c06": {
      "name": "description",
      "type": "string"
    },
    "019fba9e-d808-76a0-8cdb-801f8edada60": {
      "name": "protected",
      "type": "boolean"
    }
  },
  "name": "PolicyRuleView",
  "schemas": {
    "019fba9e-d801-7c95-9593-0a4a8e714613": {
      "fields": {
        "019fba9e-d801-7261-a805-3b9ead83fff7": {
          "name": "type",
          "type": "string"
        },
        "019fba9e-d802-747b-9ec8-a8c5988de00c": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d803-74cc-bca9-ed429492d86b": {
          "name": "expression",
          "type": "string"
        },
        "019fba9e-d804-7bc2-bc5f-349f00157f17": {
          "name": "operator",
          "type": "string"
        },
        "019fba9e-d805-7db1-a78c-9d7373d8116c": {
          "name": "conditions",
          "schema": {
            "id": "019fba9e-d801-7c95-9593-0a4a8e714613"
          },
          "type": "array"
        }
      },
      "name": "RuleNodeView"
    }
  },
  "version": "1.0.0"
}
```

---

### Update a policy rule

**`PATCH`** `/system/policies/rule/update/{name}`

Update a policy rule

- **Handler:** `system:policies:rule:update`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7935-b283-d736bb51bf98": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7bc5-926f-29cbd37bbea7"
      },
      "type": "object"
    },
    "019fba9e-d802-71ce-8ec5-766c7cca93e9": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "PolicyRuleUpdateInput",
  "schemas": {
    "019fba9e-d801-7bc5-926f-29cbd37bbea7": {
      "fields": {
        "019fba9e-d801-7c72-8727-7685fe538879": {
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
    "019fba9e-d801-7029-a1a4-a67e1ab3cdf5": {
      "name": "id",
      "type": "string"
    },
    "019fba9e-d802-77ed-8c58-de5621b21dc8": {
      "name": "name",
      "type": "string"
    },
    "019fba9e-d803-732d-afa9-4009d707d3bf": {
      "name": "ruleType",
      "type": "string"
    },
    "019fba9e-d804-70b9-9a1d-53d93e20f4ad": {
      "name": "syntax",
      "type": "string"
    },
    "019fba9e-d805-75e5-b8d4-93bd2b6da761": {
      "name": "expression",
      "type": "string"
    },
    "019fba9e-d806-7768-9c54-ad376a5f46a9": {
      "name": "rules",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-7c95-9593-0a4a8e714613"
      },
      "type": "object"
    },
    "019fba9e-d807-78a6-ae92-59961d639c06": {
      "name": "description",
      "type": "string"
    },
    "019fba9e-d808-76a0-8cdb-801f8edada60": {
      "name": "protected",
      "type": "boolean"
    }
  },
  "name": "PolicyRuleView",
  "schemas": {
    "019fba9e-d801-7c95-9593-0a4a8e714613": {
      "fields": {
        "019fba9e-d801-7261-a805-3b9ead83fff7": {
          "name": "type",
          "type": "string"
        },
        "019fba9e-d802-747b-9ec8-a8c5988de00c": {
          "name": "name",
          "type": "string"
        },
        "019fba9e-d803-74cc-bca9-ed429492d86b": {
          "name": "expression",
          "type": "string"
        },
        "019fba9e-d804-7bc2-bc5f-349f00157f17": {
          "name": "operator",
          "type": "string"
        },
        "019fba9e-d805-7db1-a78c-9d7373d8116c": {
          "name": "conditions",
          "schema": {
            "id": "019fba9e-d801-7c95-9593-0a4a8e714613"
          },
          "type": "array"
        }
      },
      "name": "RuleNodeView"
    }
  },
  "version": "1.0.0"
}
```

---

### Delete a policy rule

**`DELETE`** `/system/policies/rule/delete/{name}`

Delete a policy rule

- **Handler:** `system:policies:rule:delete`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-797f-8070-166588386a1a": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-71ed-8cd3-848195defbd0"
      },
      "type": "object"
    }
  },
  "name": "PolicyRuleDeleteInput",
  "schemas": {
    "019fba9e-d801-71ed-8cd3-848195defbd0": {
      "fields": {
        "019fba9e-d801-7565-91f3-84e9017d3679": {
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
    "019fba9e-d801-7f8e-8f57-8df154db80f2": {
      "name": "message",
      "type": "string"
    },
    "019fba9e-d802-72ae-9b93-acf77ea2a891": {
      "name": "name",
      "type": "string"
    }
  },
  "name": "RuleDeletedResult",
  "version": "1.0.0"
}
```

---

## reload

### Reload policies from database

**`GET`** `/system/policies/reload`

Reload policies from database

- **Handler:** `system:policies:reload`

#### Request Body

```json
{
  "name": "PolicyReloadInput",
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-72b5-aa8a-9a2740da4221": {
      "name": "operations",
      "type": "integer"
    },
    "019fba9e-d802-7427-90b8-387fa7a76d13": {
      "name": "rules",
      "type": "integer"
    },
    "019fba9e-d803-7aae-9ed5-56b91864f16d": {
      "name": "failed",
      "type": "integer"
    }
  },
  "name": "PolicyReloadResult",
  "version": "1.0.0"
}
```

---

## policy

### Create a policy binding

**`POST`** `/system/policies/policy/create/{name}`

Create a policy binding

- **Handler:** `system:policies:policy:create`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7f6d-8e4c-b7de415e66c3": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-760d-b217-47981718cad9"
      },
      "type": "object"
    },
    "019fba9e-d802-73ff-be86-4779560b691c": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "PolicyCreateInput",
  "schemas": {
    "019fba9e-d801-760d-b217-47981718cad9": {
      "fields": {
        "019fba9e-d801-7bc5-87f1-67deda55a30c": {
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
    "019fba9e-d801-74f0-8631-16073d75b19a": {
      "name": "id",
      "type": "string"
    },
    "019fba9e-d802-7202-90ec-d78443b43eed": {
      "name": "operation",
      "type": "string"
    },
    "019fba9e-d803-7c0f-8220-2157eebafa6f": {
      "name": "rule",
      "type": "string"
    },
    "019fba9e-d804-7195-ab97-cc4d0d999df9": {
      "name": "enabled",
      "type": "boolean"
    },
    "019fba9e-d805-708a-9e07-80b1504b986d": {
      "name": "rateLimit",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-78cf-98d3-8121f55b5cb4"
      },
      "type": "object"
    },
    "019fba9e-d806-71fa-bd33-be985905a74d": {
      "name": "throttle",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d802-73e0-b039-d63483bc7be8"
      },
      "type": "object"
    }
  },
  "name": "PolicyView",
  "schemas": {
    "019fba9e-d801-78cf-98d3-8121f55b5cb4": {
      "fields": {
        "019fba9e-d801-7403-bc97-b453b5c2153f": {
          "name": "enabled",
          "type": "boolean"
        },
        "019fba9e-d802-7278-b38c-029acc91412b": {
          "name": "identity",
          "type": "string"
        },
        "019fba9e-d803-74f4-ba7a-7df60090db0a": {
          "name": "capacity",
          "type": "integer"
        },
        "019fba9e-d804-72aa-bd8a-b5929556495b": {
          "name": "refill",
          "type": "integer"
        },
        "019fba9e-d805-70fc-aef1-cf25f6482fa1": {
          "name": "period",
          "type": "integer"
        }
      },
      "name": "RateLimitView"
    },
    "019fba9e-d802-73e0-b039-d63483bc7be8": {
      "fields": {
        "019fba9e-d801-7a3a-a673-206fee314c9a": {
          "name": "limit",
          "type": "integer"
        },
        "019fba9e-d802-731a-9a92-b9b79a321868": {
          "name": "window",
          "type": "integer"
        },
        "019fba9e-d803-7ba9-95ab-cf19e4637f30": {
          "name": "identity",
          "type": "string"
        },
        "019fba9e-d804-778e-83eb-4f94eb3e104a": {
          "name": "action",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d803-7f6b-b796-4d63ee8ae892"
          },
          "type": "object"
        }
      },
      "name": "ThrottleView"
    },
    "019fba9e-d803-7f6b-b796-4d63ee8ae892": {
      "fields": {
        "019fba9e-d801-7b91-be0d-208727a33af9": {
          "name": "message",
          "type": "string"
        },
        "019fba9e-d802-7e4b-9878-f52df35f87c5": {
          "name": "input",
          "type": "record"
        }
      },
      "name": "ThrottleActionView"
    }
  },
  "version": "1.0.0"
}
```

---

### Update a policy — set rule, enabled, or both

**`PATCH`** `/system/policies/policy/update/{name}`

Update a policy — set rule, enabled, or both

- **Handler:** `system:policies:policy:update`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7666-9c76-9b3b1f48e479": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-790f-bd7f-dc8781be1c73"
      },
      "type": "object"
    },
    "019fba9e-d802-72f0-bc2e-b4bc507a8cad": {
      "name": "payload",
      "type": "record"
    }
  },
  "name": "PolicyUpdateInput",
  "schemas": {
    "019fba9e-d801-790f-bd7f-dc8781be1c73": {
      "fields": {
        "019fba9e-d801-7895-a4bd-c29e62677112": {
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
    "019fba9e-d801-74f0-8631-16073d75b19a": {
      "name": "id",
      "type": "string"
    },
    "019fba9e-d802-7202-90ec-d78443b43eed": {
      "name": "operation",
      "type": "string"
    },
    "019fba9e-d803-7c0f-8220-2157eebafa6f": {
      "name": "rule",
      "type": "string"
    },
    "019fba9e-d804-7195-ab97-cc4d0d999df9": {
      "name": "enabled",
      "type": "boolean"
    },
    "019fba9e-d805-708a-9e07-80b1504b986d": {
      "name": "rateLimit",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-78cf-98d3-8121f55b5cb4"
      },
      "type": "object"
    },
    "019fba9e-d806-71fa-bd33-be985905a74d": {
      "name": "throttle",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d802-73e0-b039-d63483bc7be8"
      },
      "type": "object"
    }
  },
  "name": "PolicyView",
  "schemas": {
    "019fba9e-d801-78cf-98d3-8121f55b5cb4": {
      "fields": {
        "019fba9e-d801-7403-bc97-b453b5c2153f": {
          "name": "enabled",
          "type": "boolean"
        },
        "019fba9e-d802-7278-b38c-029acc91412b": {
          "name": "identity",
          "type": "string"
        },
        "019fba9e-d803-74f4-ba7a-7df60090db0a": {
          "name": "capacity",
          "type": "integer"
        },
        "019fba9e-d804-72aa-bd8a-b5929556495b": {
          "name": "refill",
          "type": "integer"
        },
        "019fba9e-d805-70fc-aef1-cf25f6482fa1": {
          "name": "period",
          "type": "integer"
        }
      },
      "name": "RateLimitView"
    },
    "019fba9e-d802-73e0-b039-d63483bc7be8": {
      "fields": {
        "019fba9e-d801-7a3a-a673-206fee314c9a": {
          "name": "limit",
          "type": "integer"
        },
        "019fba9e-d802-731a-9a92-b9b79a321868": {
          "name": "window",
          "type": "integer"
        },
        "019fba9e-d803-7ba9-95ab-cf19e4637f30": {
          "name": "identity",
          "type": "string"
        },
        "019fba9e-d804-778e-83eb-4f94eb3e104a": {
          "name": "action",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d803-7f6b-b796-4d63ee8ae892"
          },
          "type": "object"
        }
      },
      "name": "ThrottleView"
    },
    "019fba9e-d803-7f6b-b796-4d63ee8ae892": {
      "fields": {
        "019fba9e-d801-7b91-be0d-208727a33af9": {
          "name": "message",
          "type": "string"
        },
        "019fba9e-d802-7e4b-9878-f52df35f87c5": {
          "name": "input",
          "type": "record"
        }
      },
      "name": "ThrottleActionView"
    }
  },
  "version": "1.0.0"
}
```

---

### List all policy bindings

**`GET`** `/system/policies/policy/list`

List all policy bindings

- **Handler:** `system:policies:policy:list`

#### Request Body

```json
{
  "name": "PolicyListInput",
  "version": "1.0.0"
}
```

#### Response

```json
{
  "fields": {
    "019fba9e-d801-7e93-ba45-cf6dfe18c78b": {
      "name": "policies",
      "schema": {
        "id": "019fba9e-d801-7dd6-826c-8d1b3bf21f48"
      },
      "type": "array"
    }
  },
  "name": "PolicyListDocument",
  "schemas": {
    "019fba9e-d801-7dd6-826c-8d1b3bf21f48": {
      "fields": {
        "019fba9e-d801-7080-bc7b-1f5c86c7ea8f": {
          "name": "id",
          "type": "string"
        },
        "019fba9e-d802-7f2d-bb50-f7bb1ace87ac": {
          "name": "operation",
          "type": "string"
        },
        "019fba9e-d803-7452-8cdb-9ee0efe3ccf5": {
          "name": "rule",
          "type": "string"
        },
        "019fba9e-d804-7f88-8655-47a11ff8e11e": {
          "name": "enabled",
          "type": "boolean"
        },
        "019fba9e-d805-7b93-84ee-afb2b3b510fd": {
          "name": "rateLimit",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d802-78cf-98d3-8121f55b5cb4"
          },
          "type": "object"
        },
        "019fba9e-d806-75b4-8c13-2dbbe7ef1833": {
          "name": "throttle",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d803-73e0-b039-d63483bc7be8"
          },
          "type": "object"
        }
      },
      "name": "PolicyView"
    },
    "019fba9e-d802-78cf-98d3-8121f55b5cb4": {
      "fields": {
        "019fba9e-d801-7621-93f2-307ee021c270": {
          "name": "enabled",
          "type": "boolean"
        },
        "019fba9e-d802-7d42-9ed7-a567bdd5d5c6": {
          "name": "identity",
          "type": "string"
        },
        "019fba9e-d803-7dd7-8f26-b5dacc751f13": {
          "name": "capacity",
          "type": "integer"
        },
        "019fba9e-d804-7337-9d5c-95c03e798e41": {
          "name": "refill",
          "type": "integer"
        },
        "019fba9e-d805-7f35-884d-7b9e15215aeb": {
          "name": "period",
          "type": "integer"
        }
      },
      "name": "RateLimitView"
    },
    "019fba9e-d803-73e0-b039-d63483bc7be8": {
      "fields": {
        "019fba9e-d801-7b1a-a1d7-9b3c2f884bec": {
          "name": "limit",
          "type": "integer"
        },
        "019fba9e-d802-7dfc-b80f-d713cb0bbec2": {
          "name": "window",
          "type": "integer"
        },
        "019fba9e-d803-780f-a816-2bcb59295170": {
          "name": "identity",
          "type": "string"
        },
        "019fba9e-d804-7ce4-abdb-dccc3b0a6203": {
          "name": "action",
          "nullable": true,
          "schema": {
            "id": "019fba9e-d804-7f6b-b796-4d63ee8ae892"
          },
          "type": "object"
        }
      },
      "name": "ThrottleView"
    },
    "019fba9e-d804-7f6b-b796-4d63ee8ae892": {
      "fields": {
        "019fba9e-d801-7702-9b1a-85ced9020261": {
          "name": "message",
          "type": "string"
        },
        "019fba9e-d802-7516-b58f-a4853f19350a": {
          "name": "input",
          "type": "record"
        }
      },
      "name": "ThrottleActionView"
    }
  },
  "version": "1.0.0"
}
```

---
