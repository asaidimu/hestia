# Users API

## user

### Create a new user

**`POST`** `/system/users/user/create`

Create a new user

- **Handler:** `system:users:user:create`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-784a-b583-d6a3ad39fc06": {
      "name": "payload",
      "required": true,
      "schema": {
        "id": "019fba9e-d801-7729-a33d-0ffbb33843d3"
      },
      "type": "object"
    }
  },
  "name": "UserRegisterInput",
  "schemas": {
    "019fba9e-d801-7729-a33d-0ffbb33843d3": {
      "fields": {
        "019fba9e-d801-7248-b489-5230d001b5a2": {
          "name": "permissions",
          "schema": {
            "type": "string"
          },
          "type": "array"
        },
        "019fba9e-d802-7076-8063-d0c4e9ab9109": {
          "name": "email",
          "required": true,
          "type": "string"
        },
        "019fba9e-d803-7437-a02c-5ab01b05c644": {
          "name": "name",
          "required": true,
          "type": "string"
        },
        "019fba9e-d804-74d1-a451-e8f24d3e2a40": {
          "name": "password",
          "required": true,
          "type": "string"
        },
        "019fba9e-d805-76a6-a98a-71830e0426bd": {
          "name": "data",
          "type": "record"
        },
        "019fba9e-d806-7bf1-a1c5-3089b6fea30c": {
          "name": "tenant_id",
          "nullable": true,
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
    "019fba9e-d801-7756-9362-327726c6d441": {
      "name": "permissions",
      "schema": {
        "type": "string"
      },
      "type": "array"
    },
    "019fba9e-d802-755d-934e-d57b64bf2f01": {
      "name": "_id_",
      "required": true,
      "type": "string"
    },
    "019fba9e-d803-7635-a6f5-d6910eae1682": {
      "name": "email",
      "required": true,
      "type": "string"
    },
    "019fba9e-d804-756b-8cb4-b42fb83df57d": {
      "name": "name",
      "required": true,
      "type": "string"
    },
    "019fba9e-d805-7264-be73-584337df609d": {
      "name": "_metadata_",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-7633-8e3c-a079dcfbdec1"
      },
      "type": "object"
    },
    "019fba9e-d806-7a21-a6f5-e2f4b59ffcd5": {
      "name": "data",
      "type": "record"
    },
    "019fba9e-d807-7236-a40f-41a115c209be": {
      "default": -1,
      "name": "disabled",
      "nullable": true,
      "type": "integer"
    },
    "019fba9e-d808-7c13-b33e-9e128034c9c9": {
      "name": "settings",
      "type": "record"
    },
    "019fba9e-d809-70b1-ad75-88503e371c5b": {
      "name": "tenant_id",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80a-7cef-82ee-8280d9190f9a": {
      "default": 0,
      "name": "token_version",
      "nullable": true,
      "type": "integer"
    },
    "019fba9e-d80b-7e93-97a0-c4662a4bb977": {
      "name": "verified",
      "nullable": true,
      "type": "boolean"
    }
  },
  "name": "UserPublic",
  "schemas": {
    "019fba9e-d801-7633-8e3c-a079dcfbdec1": {
      "fields": {
        "019fba9e-d801-72fe-a285-c04323a05ee7": {
          "name": "checksum",
          "required": true,
          "type": "string"
        },
        "019fba9e-d802-7663-b457-0a0861040d44": {
          "name": "created",
          "required": true,
          "type": "string"
        },
        "019fba9e-d803-7bff-b5a5-0136a4518c41": {
          "name": "updated",
          "required": true,
          "type": "string"
        },
        "019fba9e-d804-7e28-bc80-2fd48567d3e0": {
          "name": "signature",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d805-7643-8815-f7fe973f7f99": {
          "name": "trace_id",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d806-7ee7-a98b-21779aa98dcc": {
          "name": "version",
          "required": true,
          "type": "number"
        }
      },
      "name": "SystemUserMetadata"
    }
  },
  "version": "1.0.0"
}
```

---

### Get user by ID

**`GET`** `/system/users/user/get/{user_id}`

Get user by ID

- **Handler:** `system:users:user:get`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-740c-857a-4d2e60e4fbf1": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7ede-ac10-e9ffd6cca9f4"
      },
      "type": "object"
    }
  },
  "name": "UserGetInput",
  "schemas": {
    "019fba9e-d801-7ede-ac10-e9ffd6cca9f4": {
      "fields": {
        "019fba9e-d801-7ab5-97ea-016ff737ee56": {
          "name": "user_id",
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
    "019fba9e-d801-7756-9362-327726c6d441": {
      "name": "permissions",
      "schema": {
        "type": "string"
      },
      "type": "array"
    },
    "019fba9e-d802-755d-934e-d57b64bf2f01": {
      "name": "_id_",
      "required": true,
      "type": "string"
    },
    "019fba9e-d803-7635-a6f5-d6910eae1682": {
      "name": "email",
      "required": true,
      "type": "string"
    },
    "019fba9e-d804-756b-8cb4-b42fb83df57d": {
      "name": "name",
      "required": true,
      "type": "string"
    },
    "019fba9e-d805-7264-be73-584337df609d": {
      "name": "_metadata_",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-7633-8e3c-a079dcfbdec1"
      },
      "type": "object"
    },
    "019fba9e-d806-7a21-a6f5-e2f4b59ffcd5": {
      "name": "data",
      "type": "record"
    },
    "019fba9e-d807-7236-a40f-41a115c209be": {
      "default": -1,
      "name": "disabled",
      "nullable": true,
      "type": "integer"
    },
    "019fba9e-d808-7c13-b33e-9e128034c9c9": {
      "name": "settings",
      "type": "record"
    },
    "019fba9e-d809-70b1-ad75-88503e371c5b": {
      "name": "tenant_id",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80a-7cef-82ee-8280d9190f9a": {
      "default": 0,
      "name": "token_version",
      "nullable": true,
      "type": "integer"
    },
    "019fba9e-d80b-7e93-97a0-c4662a4bb977": {
      "name": "verified",
      "nullable": true,
      "type": "boolean"
    }
  },
  "name": "UserPublic",
  "schemas": {
    "019fba9e-d801-7633-8e3c-a079dcfbdec1": {
      "fields": {
        "019fba9e-d801-72fe-a285-c04323a05ee7": {
          "name": "checksum",
          "required": true,
          "type": "string"
        },
        "019fba9e-d802-7663-b457-0a0861040d44": {
          "name": "created",
          "required": true,
          "type": "string"
        },
        "019fba9e-d803-7bff-b5a5-0136a4518c41": {
          "name": "updated",
          "required": true,
          "type": "string"
        },
        "019fba9e-d804-7e28-bc80-2fd48567d3e0": {
          "name": "signature",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d805-7643-8815-f7fe973f7f99": {
          "name": "trace_id",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d806-7ee7-a98b-21779aa98dcc": {
          "name": "version",
          "required": true,
          "type": "number"
        }
      },
      "name": "SystemUserMetadata"
    }
  },
  "version": "1.0.0"
}
```

---

### Update user profile

**`PATCH`** `/system/users/user/update/{user_id}`

Update user profile

- **Handler:** `system:users:user:update`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-7260-9c0f-507cced99590": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d801-7604-9a8e-911cbf4b01e1"
      },
      "type": "object"
    },
    "019fba9e-d802-7d57-88ce-2d6108d40a40": {
      "name": "arguments",
      "required": true,
      "schema": {
        "id": "019fba9e-d802-7cf0-923d-390a6bfefdea"
      },
      "type": "object"
    }
  },
  "name": "UserUpdateInput",
  "schemas": {
    "019fba9e-d801-7604-9a8e-911cbf4b01e1": {
      "fields": {
        "019fba9e-d801-7439-8c5b-b8916826d1ba": {
          "name": "permissions",
          "schema": {
            "type": "string"
          },
          "type": "array"
        },
        "019fba9e-d802-7ded-9440-45e9216c0b7c": {
          "name": "data",
          "type": "record"
        },
        "019fba9e-d803-76bb-a424-e2e19e009e9e": {
          "default": -1,
          "name": "disabled",
          "nullable": true,
          "type": "integer"
        },
        "019fba9e-d804-7d28-a18d-78640ee309c2": {
          "name": "email",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d805-708f-8d12-2551e52a200c": {
          "name": "name",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d806-7402-9281-d0d667f831cd": {
          "name": "settings",
          "type": "record"
        },
        "019fba9e-d807-75e0-9402-ed7237d37ee9": {
          "name": "verified",
          "nullable": true,
          "type": "boolean"
        }
      },
      "name": "payload"
    },
    "019fba9e-d802-7cf0-923d-390a6bfefdea": {
      "fields": {
        "019fba9e-d801-7171-be9b-4ddec1d3ddd0": {
          "name": "user_id",
          "required": true,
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
    "019fba9e-d801-7756-9362-327726c6d441": {
      "name": "permissions",
      "schema": {
        "type": "string"
      },
      "type": "array"
    },
    "019fba9e-d802-755d-934e-d57b64bf2f01": {
      "name": "_id_",
      "required": true,
      "type": "string"
    },
    "019fba9e-d803-7635-a6f5-d6910eae1682": {
      "name": "email",
      "required": true,
      "type": "string"
    },
    "019fba9e-d804-756b-8cb4-b42fb83df57d": {
      "name": "name",
      "required": true,
      "type": "string"
    },
    "019fba9e-d805-7264-be73-584337df609d": {
      "name": "_metadata_",
      "nullable": true,
      "schema": {
        "id": "019fba9e-d801-7633-8e3c-a079dcfbdec1"
      },
      "type": "object"
    },
    "019fba9e-d806-7a21-a6f5-e2f4b59ffcd5": {
      "name": "data",
      "type": "record"
    },
    "019fba9e-d807-7236-a40f-41a115c209be": {
      "default": -1,
      "name": "disabled",
      "nullable": true,
      "type": "integer"
    },
    "019fba9e-d808-7c13-b33e-9e128034c9c9": {
      "name": "settings",
      "type": "record"
    },
    "019fba9e-d809-70b1-ad75-88503e371c5b": {
      "name": "tenant_id",
      "nullable": true,
      "type": "string"
    },
    "019fba9e-d80a-7cef-82ee-8280d9190f9a": {
      "default": 0,
      "name": "token_version",
      "nullable": true,
      "type": "integer"
    },
    "019fba9e-d80b-7e93-97a0-c4662a4bb977": {
      "name": "verified",
      "nullable": true,
      "type": "boolean"
    }
  },
  "name": "UserPublic",
  "schemas": {
    "019fba9e-d801-7633-8e3c-a079dcfbdec1": {
      "fields": {
        "019fba9e-d801-72fe-a285-c04323a05ee7": {
          "name": "checksum",
          "required": true,
          "type": "string"
        },
        "019fba9e-d802-7663-b457-0a0861040d44": {
          "name": "created",
          "required": true,
          "type": "string"
        },
        "019fba9e-d803-7bff-b5a5-0136a4518c41": {
          "name": "updated",
          "required": true,
          "type": "string"
        },
        "019fba9e-d804-7e28-bc80-2fd48567d3e0": {
          "name": "signature",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d805-7643-8815-f7fe973f7f99": {
          "name": "trace_id",
          "nullable": true,
          "type": "string"
        },
        "019fba9e-d806-7ee7-a98b-21779aa98dcc": {
          "name": "version",
          "required": true,
          "type": "number"
        }
      },
      "name": "SystemUserMetadata"
    }
  },
  "version": "1.0.0"
}
```

---

### Delete user account

**`DELETE`** `/system/users/user/delete/{user_id}`

Delete user account

- **Handler:** `system:users:user:delete`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-70f6-b33d-d7caddc079a1": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7c79-bb36-cae7ba26f7ae"
      },
      "type": "object"
    }
  },
  "name": "UserDeleteInput",
  "schemas": {
    "019fba9e-d801-7c79-bb36-cae7ba26f7ae": {
      "fields": {
        "019fba9e-d801-72e1-8724-879c231f2572": {
          "name": "user_id",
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

## password

### Change account password

**`PATCH`** `/system/users/password/change/{user_id}`

Change account password

- **Handler:** `system:users:password:change`

#### Request Body

```json
{
  "fields": {
    "019fba9e-d801-72ce-a1ec-90c0317c7975": {
      "name": "arguments",
      "schema": {
        "id": "019fba9e-d801-7632-9c9f-2cadef0e9df7"
      },
      "type": "object"
    },
    "019fba9e-d802-736f-a88c-0b196e030c3a": {
      "name": "payload",
      "schema": {
        "id": "019fba9e-d802-7f77-9c5b-2919bbe47cf3"
      },
      "type": "object"
    }
  },
  "name": "UserChangePasswordInput",
  "schemas": {
    "019fba9e-d801-7632-9c9f-2cadef0e9df7": {
      "fields": {
        "019fba9e-d801-7abe-a340-bb731107f8c3": {
          "name": "user_id",
          "type": "string"
        }
      },
      "name": "arguments"
    },
    "019fba9e-d802-7f77-9c5b-2919bbe47cf3": {
      "fields": {
        "019fba9e-d801-725a-89e0-13e05b7fd809": {
          "name": "current",
          "type": "string"
        },
        "019fba9e-d802-7415-805f-0707d845ceda": {
          "name": "new",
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
