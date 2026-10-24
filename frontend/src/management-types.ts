export interface Recurrence {
  kind: 'weekly' | 'monthly' | 'biweekly' | 'dates';
  weekdays?: number[];
  ordinals?: number[];
  anchor?: string;
  dates?: string[];
  include?: string[];
  exclude?: string[];
}

export interface Municipality {
  code: string;
  name: string;
  no_waste_actions: string[];
}

export interface Rule {
  area_key: string;
  area_label: string;
  scope_note: string;
  category_id: string;
  category_label: string;
  schedule: Recurrence;
  requires_confirmation: boolean;
}

export interface Source {
  last_error?: string;
  source?: {
    name: string;
    title?: string;
    kind: string;
    unknowns?: string[];
    license_status: string;
    license_url?: string;
  };
  parse_status?: string;
  parse_error?: string;
  rule_count?: number;
  source_rows?: number;
  municipality_code: string;
  source_id: string;
  source_url: string;
  dataset_id: number | null;
  status: string;
  last_fetch_status: string;
  last_fetched_at?: string | null;
  checked_at: string | null;
  pending_count: number;
  document: {
    period_status?: string;
    rules: Rule[];
    valid_from: string;
    valid_until_exclusive: string;
    coverage_note: string;
    license: string;
    license_url: string;
  } | null;
}

export interface Preview {
  added: string[];
  changed: number[];
  cancelled: number[];
  blocked: number[];
  preview_token: string;
}
