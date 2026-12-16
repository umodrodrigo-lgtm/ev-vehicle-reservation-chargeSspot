export type Role = 'client' | 'admin';

export interface User {
  id: string;
  full_name: string;
  email: string;
  phone: string | null;
  /** Null until the mobile number is verified by a voice call (client accounts are limited until then). */
  phone_verified_at: string | null;
  role: Role;
  status: 'active' | 'blocked';
  no_show_strikes: number;
  booking_blocked_until: string | null;
  notify_email: boolean;
  notify_in_app: boolean;
  last_login_at: string | null;
  created_at: string;
}

export type CallStatus = 'queued' | 'ringing' | 'answered' | 'completed' | 'no_answer' | 'busy' | 'failed';

export interface PhoneVerificationStatus {
  phone: string | null;
  verified: boolean;
  resend_after_seconds: number;
  code_length: number;
  max_calls_per_hour: number;
  verification: {
    id: string;
    phone: string;
    call_status: CallStatus;
    hangup_cause: string | null;
    attempts_left: number;
    expires_at: string;
    expired: boolean;
    created_at: string;
  } | null;
}

export interface Session {
  access_token: string;
  token_type: string;
  expires_in: number;
  expires_at: string;
  user: User;
}

export type CurrentType = 'AC' | 'DC';
export type LiveStatus = 'available' | 'reserved' | 'charging' | 'maintenance' | 'offline';

export interface DayHours {
  open: string;
  close: string;
}
export type OpeningHours = Partial<Record<'mon' | 'tue' | 'wed' | 'thu' | 'fri' | 'sat' | 'sun', DayHours[]>>;

export interface StationSummary {
  id: string;
  name: string;
  description: string | null;
  address: string;
  city: string;
  lat: number;
  lng: number;
  opening_hours: OpeningHours;
  is_open_now: boolean;
  amenities: string[];
  images: string[];
  phone: string | null;
  avg_rating: number;
  review_count: number;
  distance_m: number | null;
  connectors: string[];
  max_power_kw: number;
  has_ac: boolean;
  has_dc: boolean;
  chargers_total: number;
  chargers_available: number;
  chargers_compatible: number | null;
  is_favorite: boolean;
}

export interface Compatibility {
  compatible: boolean;
  matching_connectors: string[];
  effective_power_kw: number;
  reason?: string;
}

export interface Charger {
  id: string;
  station_id: string;
  station_name?: string;
  label: string;
  power_kw: number;
  current_type: CurrentType;
  status: 'available' | 'maintenance' | 'offline';
  live_status: LiveStatus;
  connectors: string[];
  next_reservation_at?: string;
  compatibility?: Compatibility;
}

export interface StationDetail extends StationSummary {
  chargers: Charger[];
}

export interface Paged<T> {
  data: T[];
  page: number;
  page_size: number;
  total_items: number;
  total_pages: number;
}

export interface ConnectorType {
  id: string;
  code: string;
  name: string;
  current_type: CurrentType;
}

export interface PublicStats {
  stations: number;
  cities: number;
  chargers: number;
  dc_chargers: number;
  available_now: number;
  max_power_kw: number;
}

export interface Brand {
  id: string;
  name: string;
  logo_url: string | null;
  model_count: number;
}

export interface VehicleModel {
  id: string;
  brand_id: string;
  name: string;
  body_type: string;
  image_url: string | null;
  variant_count: number;
}

export interface Variant {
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
  connectors: string[];
  brand_id?: string;
  brand_name?: string;
  model_name?: string;
  body_type?: string;
}

export interface UserVehicle {
  id: string;
  nickname: string | null;
  plate_no: string | null;
  is_default: boolean;
  created_at: string;
  variant: Variant;
}

export interface VehicleRequest {
  id: string;
  brand_name: string;
  model_name: string;
  variant_name: string | null;
  year: number | null;
  notes: string | null;
  status: 'pending' | 'approved' | 'rejected';
  admin_note: string | null;
  reviewed_at: string | null;
  created_at: string;
}

export interface Review {
  id: string;
  rating: number;
  comment: string | null;
  author: string;
  is_mine: boolean;
  created_at: string;
  edited: boolean;
}

export interface StationReviews extends Paged<Review> {
  breakdown: Record<'1' | '2' | '3' | '4' | '5', number>;
}

export interface MyReview {
  id: string;
  station_id: string;
  rating: number;
  comment: string | null;
  status: 'published' | 'hidden';
  created_at: string;
  updated_at: string;
}

// ---- Booking (Phase 5)

export type ReservationStatus = 'pending' | 'confirmed' | 'checked_in' | 'completed' | 'cancelled' | 'no_show';

export interface Reservation {
  id: string;
  code: string;
  status: ReservationStatus;
  start_time: string;
  end_time: string;
  duration_minutes: number;
  start_soc: number;
  target_soc: number;
  estimated_kwh: number;
  effective_power_kw: number;
  hold_expires_at: string | null;
  /** Check-in PIN, present once the booking is confirmed. */
  pin: string | null;
  /** Token encoded in the check-in QR code (same visibility as the PIN). */
  qr_token: string | null;
  checkin_method: CheckInMethod | null;
  confirmed_at: string | null;
  checked_in_at: string | null;
  completed_at: string | null;
  cancelled_at: string | null;
  cancel_reason: string | null;
  created_at: string;
  station: { id: string; name: string; address: string; city: string; lat: number; lng: number; phone: string | null };
  charger: { id: string; label: string; power_kw: number; current_type: CurrentType };
  connector: { code: string; name: string };
  vehicle: { id: string; name: string; model: string; variant_name: string; plate_no: string | null };
  can_cancel: boolean;
  /** Cancelling after this time counts as a missed-booking strike. */
  free_cancel_until: string | null;
  /** Check-in window (confirmed bookings). */
  checkin_opens_at: string | null;
  checkin_closes_at: string | null;
  /** The charging session, once checked in (single-booking reads only). */
  session?: ChargingSession;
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
  max_active_bookings: number;
  timezone: string;
}

export interface Quote {
  charger_id: string;
  user_vehicle_id: string;
  connectors: string[];
  connector: string;
  effective_power_kw: number;
  estimated_kwh: number;
  estimated_minutes: number;
  suggested_minutes: number;
  reaches_target: boolean;
  min_minutes: number;
  max_minutes: number;
  slot_minutes: number;
}

export type SlotReason = 'past' | 'too_far' | 'closes' | 'booked' | 'maintenance';

export interface Slot {
  start: string;
  end: string;
  available: boolean;
  reason?: SlotReason;
}

export interface Availability {
  charger_id: string;
  date: string;
  timezone: string;
  duration_minutes: number;
  slot_minutes: number;
  buffer_minutes: number;
  bookable_from: string;
  bookable_until: string;
  slots: Slot[];
}

export interface CancelResult {
  booking: Reservation;
  late: boolean;
  strikes: number;
  blocked_until: string | null;
}

export interface AppNotification {
  id: string;
  type: string;
  title: string;
  body: string;
  data: { reservation_id?: string; code?: string } & Record<string, unknown>;
  read_at: string | null;
  created_at: string;
}

export interface NotificationList extends Paged<AppNotification> {
  unread: number;
}

export type CheckInMethod = 'app' | 'pin' | 'qr' | 'admin';

export interface ChargingSession {
  id: string;
  reservation_id: string;
  status: 'active' | 'completed' | 'stopped';
  started_at: string;
  ended_at: string | null;
  end_reason: 'target_reached' | 'time_up' | 'user_stopped' | 'admin_stopped' | null;
  /** Charger output for this car. */
  power_kw: number;
  /** Current rate into the battery (0 once ended). */
  charging_kw: number;
  kwh_delivered: number;
  start_soc: number;
  current_soc: number;
  target_soc: number;
  /** Active sessions: when charging is expected to stop. */
  estimated_finish_at: string | null;
  ends_by: string;
  /** Simulation speed-up (1 = real time). */
  sim_speed: number;
}

/** What a charger screen shows after check-in. */
export interface CheckInResult {
  code: string;
  first_name: string;
  charger_label: string;
  station_name: string;
  target_soc: number;
  ends_by: string;
}

export type IssueType = 'charger_fault' | 'connector_damaged' | 'bay_blocked' | 'safety' | 'wrong_info' | 'other';

export interface IssueReport {
  id: string;
  station_id: string;
  charger_id: string | null;
  reservation_id: string | null;
  type: IssueType;
  description: string;
  status: 'open' | 'in_progress' | 'resolved' | 'closed';
  admin_note: string | null;
  created_at: string;
  station_name?: string;
  charger_label?: string | null;
}
