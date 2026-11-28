// Auto-generated from anansi schemas — do not edit


export interface _metadata_ {
  checksum: string;
  created: string;
  signature?: string;
  trace_id?: string;
  updated: string;
  version: number;
}

export interface notification_action {
  arguments?: unknown;
  label: string;
  message?: string;
  url?: string;
}

/** In-app notification inbox per user */
export interface _notifications_ {
  _id_: string;
  _metadata_?: _metadata_;
  actions?: notification_action[];
  body?: string;
  created_at?: number;
  data?: unknown;
  expires_at?: number;
  read?: boolean;
  subject: string;
  tenant_id?: string;
  type: string;
  user_id: string;
}
