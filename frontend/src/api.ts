import type { Recurrence } from './management';
import { authGeneration } from './auth-generation';
export type Role = 'desk' | 'field' | 'supporter';
export interface Session {
  account: { id: number; name: string; role: Role };
  csrf_token: string;
}
export interface List<T> {
  items: T[];
  fetched_at: string;
}
export interface Detail<T> {
  data: T;
  fetched_at: string;
}
export interface Household {
  id: number;
  label: string;
  needs_review?: boolean;
  plans?: Plan[];
}
export interface WorkInfo {
  building_address: string;
  room: string;
  collection_point: string;
  work_notes: string;
  no_waste_action: 'report_only' | 'contact_desk';
  map_url: string | null;
}
export interface Plan {
  municipality_code?: string;
  waste_type?: string;
  category_label?: string;
  area_key?: string;
  recurrence?: Recurrence | null;
  municipal_dataset_id?: number | null;
  public_status?: string;
  version?: number;
  agreement_note?: string;
  confirmed_public_weekdays: number[];
  current_public_weekdays: number[];
  id: number;
  agreed_weekdays: number[];
  valid_from: string;
  valid_until_exclusive: string;
  assigned_to: number | null;
  assigned_name?: string | null;
  needs_review: boolean;
}
export interface DeskHousehold extends Household, WorkInfo {
  municipality_code?: string;
  version?: number;
  address_verified?: boolean;
  district: string;
  contact_method: string;
  private_contact: string;
  plans: Plan[];
}
export interface PublicVisit {
  suspension_status: string | null;
  followup_status: string | null;
  schedule_report_mismatch: boolean;
  id: number;
  household_id: number;
  label: string;
  visit_date: string;
  waste_type: string;
  category_label?: string;
  schedule_status: 'scheduled' | 'suspended' | 'cancelled';
  performed_at: string | null;
  result: 'collected' | 'no_waste' | 'unable_to_collect' | 'not_visited' | null;
}
export interface DeskVisit extends PublicVisit {
  report: ReportView | null;
  pending_suspension_ids: number[];
  undelivered_suspension_ids: number[];
  assigned_to: number | null;
  assigned_name?: string | null;
  unreported: boolean;
}
export interface FieldVisit extends PublicVisit, WorkInfo {
  report: ReportView | null;
}
export interface Portal extends Household {
  pending: PublicVisit[];
  next_visit: PublicVisit | null;
  next_visits?: PublicVisit[];
  suspended: PublicVisit[];
  recent: PublicVisit[];
  desk_contact: string;
}
export interface Rules
  extends List<{ district: string; waste_type: string; weekdays: number[] }> {
  sources?: {
    municipality_code: string;
    status: string;
    last_fetch_status: string;
  }[];
  dataset: { source_url: string };
  import: {
    last_success_at: string;
    last_run_at: string;
    last_run_status: string;
    stale: boolean;
  };
}
export class APIError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}
export async function api<T>(
  path: string,
  options: RequestInit & { notifyUnauthorized?: boolean } = {},
): Promise<T> {
  const generation = authGeneration();
  const { notifyUnauthorized = true, ...request } = options;
  const res = await fetch(`/api/v1${path}`, {
    ...request,
    credentials: 'same-origin',
    cache: 'no-store',
    headers: { ...options.headers },
  });
  if (!res.ok) {
    let message = '通信に失敗しました。再度お試しください。';
    try {
      const body = (await res.json()) as { message?: string };
      message = body.message || message;
    } catch {
      /* retain safe message */
    }
    if (
      res.status === 401 &&
      notifyUnauthorized &&
      !options.signal?.aborted &&
      generation === authGeneration()
    ) {
      window.dispatchEvent(
        new CustomEvent('session-expired', { detail: { generation } }),
      );
    }
    throw new APIError(res.status, message);
  }
  return res.json() as Promise<T>;
}
export interface Receipt {
  id: number;
  version: number;
}
export interface Notice {
  id: number;
  recipient: string;
  method: string;
  outcome: string;
  delivery_confirmed: boolean;
  contacted_at: string;
  recorded_by: number;
}
export interface Suspension {
  id: number;
  visit_id: number;
  household_id: number;
  label: string;
  visit_date: string;
  requester_type: string;
  requester_name: string;
  received_method: string;
  received_at: string;
  received_by: number;
  status: 'pending' | 'applied' | 'rejected';
  version: number;
  evidence_type: string;
  evidence_note: string;
  rejection_reason: string;
  decided_at: string | null;
  decided_by: number | null;
  notices: Notice[];
}
export interface Case extends CaseState {
  id: number;
  visit_id: number;
  household_id: number;
  label: string;
  visit_date: string;
  requested: boolean;
  schedule_report_mismatch: boolean;
  status: 'open' | 'closed';
  version: number;
  resolution: string;
  closed_at: string | null;
  closed_by: number | null;
  result: string;
  reason: string;
  note: string;
  other_open_ids: number[];
}
export interface CaseState {
  owner_id?: number | null;
  owner_name?: string;
  owner_since?: string | null;
  next_action?: string;
  due_at?: string | null;
  handover_to?: number | null;
  handover_name?: string;
  handover_requested_by?: number | null;
  handover_requested_at?: string | null;
  handover_reason?: string;
}
export interface CaseEvent {
  id: number;
  case_version: number;
  event_type: string;
  actor_id: number;
  actor_name: string;
  recorded_at: string;
  note: string;
  before: CaseState | null;
  after: CaseState;
}
export interface Case {
  created_at?: string;
  updated_at?: string | null;
  municipality_code?: string;
  owner_available?: boolean;
  handover_target_available?: boolean;
  is_overdue?: boolean;
  allowed_actions?: string[];
  events?: CaseEvent[];
}
export interface ReportView {
  result: string;
  performed_at: string | null;
  reason: string;
  note: string;
  request_followup: boolean;
  reported_at: string;
}
