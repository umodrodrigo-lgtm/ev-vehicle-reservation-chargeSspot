export type Role = 'client' | 'admin';
export type CurrentType = 'AC' | 'DC';
export type LiveStatus = 'available' | 'reserved' | 'charging' | 'maintenance' | 'offline';
export type BookingStatus = 'pending' | 'confirmed' | 'checked_in' | 'completed' | 'cancelled' | 'no_show';

export interface User {
  id: string;
  full_name: string;
  email: string;
  phone: string | null;
  /** Null until the mobile number is verified by a voice call. */
  phone_verified_at: string | null;
  /** Set when an admin deleted the account but it was kept (anonymised) for its booking history. */
  deleted_at?: string | null;
  role: Role;
  status: 'active' | 'blocked';
  no_show_strikes: number;
  booking_blocked_until: string | null;
  notify_email: boolean;
  notify_in_app: boolean;
  last_login_at: string | null;
  created_at: string;
}

export interface Session {
  access_token: string;
  expires_at: string;
  user: User;
}

export interface Paged<T> {
  data: T[];
  page: number;
  page_size: number;
  total_items: number;
  total_pages: number;
}

// ---- Dashboard

export interface Dashboard {
  generated_at: string;
  timezone: string;
  counts: {
    stations_total: number;
    stations_active: number;
    users_total: number;
    users_new_7d: number;
    sessions_active: number;
    reports_open: number;
    vehicle_requests_pending: number;
    messages_new: number;
    reviews_7d: number;
  };
  chargers: Record<LiveStatus, number>;
  today: Partial<Record<BookingStatus, number>>;
  energy_today: { kwh: number; sessions: number };
  energy_30d: { kwh: number; sessions: number };
  by_day: { day: string; total: number; completed: number; cancelled: number; no_show: number; kwh: number }[];
  by_hour: number[];
  top_stations: { id: string; name: string; city: string; bookings: number; kwh: number; no_shows: number }[];
  no_show_rate_30d: number;
  live_sessions: number;
  ws_connections: number;
}

// ---- Stations

export type DayKey = 'mon' | 'tue' | 'wed' | 'thu' | 'fri' | 'sat' | 'sun';
export interface DayHours {
  open: string;
  close: string;
}
export type OpeningHours = Partial<Record<DayKey, DayHours[]>>;

export interface StationRow {
  id: string;
  name: string;
  city: string;
  address: string;
  status: 'active' | 'disabled';
  avg_rating: number;
  review_count: number;
  created_at: string;
  is_open_now: boolean;
  charger_count: number;
  available_count: number;
  charging_count: number;
  down_count: number;
  open_reports: number;
}

export interface AdminCharger {
  id: string;
  station_id: string;
  label: string;
  power_kw: number;
  current_type: CurrentType;
  status: 'available' | 'maintenance' | 'offline';
  live_status: LiveStatus;
  connectors: string[];
  next_reservation_at?: string;
}

export interface StationDetail {
  id: string;
  name: string;
  description: string | null;
  address: string;
  city: string;
  lat: number;
  lng: number;
  opening_hours: OpeningHours;
  amenities: string[];
  phone: string | null;
  status: 'active' | 'disabled';
  avg_rating: number;
  review_count: number;
  is_open_now: boolean;
  created_at: string;
  updated_at: string;
  chargers: AdminCharger[];
}

export interface StationInput {
  name: string;
  description: string | null;
  address: string;
  city: string;
  lat: number;
  lng: number;
  opening_hours: OpeningHours;
  amenities: string[];
  phone: string | null;
  status: 'active' | 'disabled';
}

export interface ChargerInput {
  label: string;
  power_kw: number;
  current_type: CurrentType;
  status: 'available' | 'maintenance' | 'offline';
  connectors: string[];
}

export interface MaintenanceBlock {
  id: string;
  charger_id: string;
  start_time: string;
  end_time: string;
  reason: string;
  created_by_name: string | null;
  created_at: string;
}

export interface ConflictBooking {
  id: string;
  code: string;
  status: BookingStatus;
  start_time: string;
  end_time: string;
  full_name: string;
}

// ---- Bookings

export interface BookingRow {
  id: string;
  code: string;
  status: BookingStatus;
  start_time: string;
  end_time: string;
  start_soc: number;
  target_soc: number;
  estimated_kwh: number;
  effective_power_kw: number;
  checked_in_at: string | null;
  checkin_method: string | null;
  cancelled_at: string | null;
  created_at: string;
  user_id: string;
  user_name: string;
  user_email: string;
  station_id: string;
  station_name: string;
  charger_id: string;
  charger_label: string;
  current_type: CurrentType;
  kwh_delivered: number | null;
  session_status: string | null;
}

export interface ChargingSession {
  id: string;
  reservation_id: string;
  status: 'active' | 'completed' | 'stopped';
  started_at: string;
  ended_at: string | null;
  end_reason: 'target_reached' | 'time_up' | 'user_stopped' | 'admin_stopped' | null;
  power_kw: number;
  charging_kw: number;
  kwh_delivered: number;
  start_soc: number;
  current_soc: number;
  target_soc: number;
  estimated_finish_at: string | null;
  ends_by: string;
  sim_speed: number;
}

export interface LiveSession extends ChargingSession {
  code: string;
  user_id: string;
  user_name: string;
  station_id: string;
  station_name: string;
  charger_id: string;
  charger_label: string;
}

export interface BookingDetail {
  id: string;
  code: string;
  status: BookingStatus;
  start_time: string;
  end_time: string;
  duration_minutes: number;
  start_soc: number;
  target_soc: number;
  estimated_kwh: number;
  effective_power_kw: number;
  hold_expires_at: string | null;
  checkin_method: string | null;
  confirmed_at: string | null;
  checked_in_at: string | null;
  completed_at: string | null;
  cancelled_at: string | null;
  cancel_reason: string | null;
  created_at: string;
  checkin_opens_at: string | null;
  checkin_closes_at: string | null;
  station: { id: string; name: string; address: string; city: string };
  charger: { id: string; label: string; power_kw: number; current_type: CurrentType };
  connector: { code: string; name: string };
  vehicle: { id: string; name: string; model: string; variant_name: string; plate_no: string | null };
  session?: ChargingSession;
  user: { id: string; full_name: string; email: string; phone: string | null; status: string; no_show_strikes: number };
}

// ---- Users

export interface UserVehicle {
  id: string;
  nickname: string | null;
  plate_no: string | null;
  is_default: boolean;
  brand_name: string;
  model_name: string;
  variant_name: string;
  connectors: string[];
}

// ---- Phone verification
export type CallStatus = 'queued' | 'ringing' | 'answered' | 'completed' | 'no_answer' | 'busy' | 'failed';
export type VerificationResult = 'verified' | 'pending' | 'expired' | 'locked' | 'replaced';

export interface PhoneVerificationRow {
  id: string;
  user_id: string;
  user_name: string;
  user_email: string;
  phone: string;
  call_status: CallStatus;
  call_id: string | null;
  hangup_cause: string | null;
  attempts: number;
  max_attempts: number;
  expires_at: string;
  verified_at: string | null;
  cancelled_at: string | null;
  created_at: string;
  updated_at: string;
  result: VerificationResult;
}

export interface PhoneVerificationSummary {
  unverified_clients: number;
  verified_clients: number;
  period_days: number;
  calls: number;
  answered: number;
  unreached: number;
  verified: number;
}

export interface UserDetail {
  user: User;
  stats: { bookings: number; completed: number; cancelled: number; no_shows: number; kwh: number };
  vehicles: UserVehicle[];
}

// ---- Catalog

export type BodyType = 'hatchback' | 'sedan' | 'suv' | 'crossover' | 'mpv' | 'pickup' | 'van' | 'other';

export interface VariantRow {
  id: string;
  model_id: string;
  variant_name: string;
  year_from: number;
  year_to: number | null;
  battery_capacity_kwh: number;
  usable_battery_kwh: number;
  max_ac_power_kw: number;
  max_dc_power_kw: number | null;
  range_km: number;
  is_active: boolean;
  model_name: string;
  body_type: BodyType;
  brand_id: string;
  brand_name: string;
  connectors: string[];
  owners: number;
}

export interface VariantInput {
  brand_name: string;
  model_name: string;
  body_type: BodyType;
  variant_name: string;
  year_from: number;
  year_to: number | null;
  battery_capacity_kwh: number;
  usable_battery_kwh: number;
  max_ac_power_kw: number;
  max_dc_power_kw: number | null;
  range_km: number;
  is_active: boolean;
  connectors: string[];
}

export interface VehicleRequest {
  id: string;
  user_id: string;
  brand_name: string;
  model_name: string;
  variant_name: string | null;
  year: number | null;
  notes: string | null;
  status: 'pending' | 'approved' | 'rejected';
  admin_note: string | null;
  resolved_variant_id: string | null;
  reviewed_at: string | null;
  created_at: string;
  user_name: string;
  user_email: string;
}

// ---- Moderation

export interface ReviewRow {
  id: string;
  user_id: string;
  station_id: string;
  rating: number;
  comment: string | null;
  status: 'published' | 'hidden';
  created_at: string;
  user_name: string;
  user_email: string;
  station_name: string;
}

export type ReportStatus = 'open' | 'in_progress' | 'resolved' | 'closed';

export interface ReportRow {
  id: string;
  user_id: string;
  station_id: string;
  charger_id: string | null;
  reservation_id: string | null;
  type: string;
  description: string;
  status: ReportStatus;
  admin_note: string | null;
  resolved_at: string | null;
  created_at: string;
  user_name: string;
  user_email: string;
  station_name: string;
  charger_label: string | null;
  reservation_code: string | null;
}

export interface MessageRow {
  id: string;
  name: string;
  email: string;
  subject: string;
  message: string;
  status: 'new' | 'read' | 'archived';
  created_at: string;
}

export interface AuditRow {
  id: string;
  actor_id: string | null;
  action: string;
  entity: string;
  entity_id: string | null;
  metadata: Record<string, unknown>;
  ip: string | null;
  created_at: string;
  actor_name: string | null;
  actor_email: string | null;
}

export interface AuditList extends Paged<AuditRow> {
  actions: string[];
}

export interface BookingRules {
  slot_minutes: number;
  buffer_minutes: number;
  grace_minutes: number;
  max_advance_days: number;
  cancel_cutoff_minutes: number;
  max_strikes: number;
  hold_minutes: number;
  block_days: number;
  min_booking_minutes: number;
  max_booking_minutes: number;
  updated_at?: string;
}
