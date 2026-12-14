import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from './api';
import type {
  Availability,
  BookingRules,
  CancelResult,
  Charger,
  CheckInResult,
  IssueReport,
  IssueType,
  NotificationList,
  Quote,
  Reservation,
  Brand,
  ConnectorType,
  MyReview,
  Paged,
  PublicStats,
  StationDetail,
  StationReviews,
  StationSummary,
  UserVehicle,
  Variant,
  VehicleModel,
  VehicleRequest,
} from './types';

export interface StationFilters {
  q?: string;
  city?: string;
  connector?: string;
  current?: '' | 'AC' | 'DC';
  min_power_kw?: string;
  open_now?: boolean;
  available?: boolean;
  lat?: number;
  lng?: number;
  radius_km?: number;
  /** A signed-in user's vehicle: restricts results to compatible stations. */
  vehicle_id?: string;
}

function toParams(f: StationFilters) {
  const p: Record<string, string | number | boolean> = { page_size: 500 };
  for (const [k, v] of Object.entries(f)) {
    if (v === undefined || v === '' || v === false || v === null) continue;
    p[k] = v as string | number | boolean;
  }
  return p;
}

export const useStations = (f: StationFilters, opts: { favorites?: boolean; enabled?: boolean } = {}) =>
  useQuery({
    queryKey: [opts.favorites ? 'favorites' : 'stations', f],
    queryFn: async () =>
      (await api.get<Paged<StationSummary>>(opts.favorites ? '/me/favorites' : '/stations', { params: toParams(f) })).data,
    placeholderData: keepPreviousData,
    enabled: opts.enabled ?? true,
  });

export const useStation = (id: string | undefined, vehicleId?: string) =>
  useQuery({
    queryKey: ['station', id, vehicleId ?? null],
    queryFn: async () =>
      (await api.get<StationDetail>(`/stations/${id}`, { params: vehicleId ? { vehicle_id: vehicleId } : undefined })).data,
    enabled: !!id,
    placeholderData: keepPreviousData,
    refetchInterval: 60_000, // fallback; live updates arrive over the WebSocket (lib/live.tsx)
  });

// ---- Reviews

export const useStationReviews = (stationId: string | undefined, page = 1) =>
  useQuery({
    queryKey: ['reviews', stationId, page],
    queryFn: async () =>
      (await api.get<StationReviews>(`/stations/${stationId}/reviews`, { params: { page, page_size: 5 } })).data,
    enabled: !!stationId,
    placeholderData: keepPreviousData,
  });

export const useMyReview = (stationId: string | undefined, enabled: boolean) =>
  useQuery({
    queryKey: ['my-review', stationId],
    queryFn: async () => {
      try {
        return (await api.get<MyReview>(`/me/reviews/${stationId}`)).data;
      } catch (e) {
        if ((e as { status?: number }).status === 404) return null;
        throw e;
      }
    },
    enabled: !!stationId && enabled,
  });

export function useReviewMutations(stationId: string) {
  const qc = useQueryClient();
  const invalidate = () => {
    qc.invalidateQueries({ queryKey: ['reviews', stationId] });
    qc.invalidateQueries({ queryKey: ['my-review', stationId] });
    qc.invalidateQueries({ queryKey: ['station', stationId] });
  };
  return {
    save: useMutation({
      mutationFn: async (v: { rating: number; comment: string }) =>
        (await api.put<MyReview>(`/me/reviews/${stationId}`, v)).data,
      onSuccess: invalidate,
    }),
    remove: useMutation({
      mutationFn: async () => api.delete(`/me/reviews/${stationId}`),
      onSuccess: invalidate,
    }),
  };
}

// ---- Favorites

export function useToggleFavorite() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, favorite }: { id: string; favorite: boolean }) =>
      favorite ? api.put(`/me/favorites/${id}`) : api.delete(`/me/favorites/${id}`),
    onSuccess: (_d, { id }) => {
      qc.invalidateQueries({ queryKey: ['favorites'] });
      qc.invalidateQueries({ queryKey: ['stations'] });
      qc.invalidateQueries({ queryKey: ['station', id] });
    },
  });
}

// ---- Vehicle catalog (public) and my vehicles

export const useBrands = () =>
  useQuery({
    queryKey: ['catalog', 'brands'],
    queryFn: async () => (await api.get<{ data: Brand[] }>('/vehicles/catalog/brands')).data.data,
    staleTime: 10 * 60_000,
  });

export const useModels = (brandId: string | undefined) =>
  useQuery({
    queryKey: ['catalog', 'models', brandId],
    queryFn: async () => (await api.get<{ data: VehicleModel[] }>(`/vehicles/catalog/brands/${brandId}/models`)).data.data,
    enabled: !!brandId,
    staleTime: 10 * 60_000,
  });

export const useVariants = (modelId: string | undefined) =>
  useQuery({
    queryKey: ['catalog', 'variants', modelId],
    queryFn: async () => (await api.get<{ data: Variant[] }>(`/vehicles/catalog/models/${modelId}/variants`)).data.data,
    enabled: !!modelId,
    staleTime: 10 * 60_000,
  });

export const useMyVehicles = (enabled = true) =>
  useQuery({
    queryKey: ['my-vehicles'],
    queryFn: async () => (await api.get<{ data: UserVehicle[] }>('/me/vehicles')).data.data,
    enabled,
  });

export const useVehicleRequests = () =>
  useQuery({
    queryKey: ['vehicle-requests'],
    queryFn: async () => (await api.get<{ data: VehicleRequest[] }>('/me/vehicle-requests')).data.data,
  });

export function useVehicleMutations() {
  const qc = useQueryClient();
  const done = () => {
    qc.invalidateQueries({ queryKey: ['my-vehicles'] });
  };
  return {
    add: useMutation({
      mutationFn: async (v: { variant_id: string; nickname?: string; plate_no?: string; is_default?: boolean }) =>
        (await api.post<UserVehicle>('/me/vehicles', v)).data,
      onSuccess: done,
    }),
    update: useMutation({
      mutationFn: async ({ id, ...v }: { id: string; nickname: string; plate_no: string }) =>
        (await api.patch<UserVehicle>(`/me/vehicles/${id}`, v)).data,
      onSuccess: done,
    }),
    setDefault: useMutation({
      mutationFn: async (id: string) => (await api.post<UserVehicle>(`/me/vehicles/${id}/default`)).data,
      onSuccess: done,
    }),
    remove: useMutation({
      mutationFn: async (id: string) => api.delete(`/me/vehicles/${id}`),
      onSuccess: done,
    }),
    request: useMutation({
      mutationFn: async (v: { brand_name: string; model_name: string; variant_name?: string; year?: number; notes?: string }) =>
        (await api.post<VehicleRequest>('/me/vehicle-requests', v)).data,
      onSuccess: () => qc.invalidateQueries({ queryKey: ['vehicle-requests'] }),
    }),
  };
}

export const useCities = () =>
  useQuery({
    queryKey: ['cities'],
    queryFn: async () =>
      (await api.get<{ data: { city: string; station_count: number }[] }>('/stations/cities')).data.data,
    staleTime: 10 * 60_000,
  });

export const useConnectorTypes = () =>
  useQuery({
    queryKey: ['connector-types'],
    queryFn: async () => (await api.get<{ data: ConnectorType[] }>('/connector-types')).data.data,
    staleTime: 60 * 60_000,
  });

export const usePublicStats = () =>
  useQuery({
    queryKey: ['public-stats'],
    queryFn: async () => (await api.get<PublicStats>('/stats')).data,
    refetchInterval: 60_000,
  });

// ---- Booking

export const useCharger = (id: string | undefined, vehicleId?: string) =>
  useQuery({
    queryKey: ['charger', id, vehicleId ?? null],
    queryFn: async () => (await api.get<Charger>(`/chargers/${id}`, { params: vehicleId ? { vehicle_id: vehicleId } : undefined })).data,
    enabled: !!id,
    placeholderData: keepPreviousData,
  });

export const useBookingRules = () =>
  useQuery({
    queryKey: ['booking-rules'],
    queryFn: async () => (await api.get<BookingRules>('/booking-rules')).data,
    staleTime: 5 * 60_000,
  });

export interface QuoteInput {
  charger_id: string;
  user_vehicle_id: string;
  start_soc: number;
  target_soc: number;
  connector?: string;
}

export const useQuote = (input: QuoteInput | null) =>
  useQuery({
    queryKey: ['quote', input],
    queryFn: async () => (await api.post<Quote>('/me/reservations/quote', input)).data,
    enabled: !!input,
    placeholderData: keepPreviousData,
    retry: false,
  });

export const useAvailability = (chargerId: string | undefined, date: string, durationMinutes: number | undefined) =>
  useQuery({
    queryKey: ['availability', chargerId, date, durationMinutes],
    queryFn: async () =>
      (await api.get<Availability>(`/chargers/${chargerId}/availability`, { params: { date, duration_minutes: durationMinutes } })).data,
    enabled: !!chargerId && !!durationMinutes,
    placeholderData: keepPreviousData,
    refetchInterval: 60_000,
    retry: false,
  });

export const useReservations = (scope: 'upcoming' | 'past', pageSize = 10) =>
  useInfiniteQuery({
    queryKey: ['reservations', scope, pageSize],
    queryFn: async ({ pageParam }) =>
      (await api.get<Paged<Reservation>>('/me/reservations', { params: { scope, page: pageParam, page_size: pageSize } })).data,
    initialPageParam: 1,
    getNextPageParam: (last) => (last.page < last.total_pages ? last.page + 1 : undefined),
  });

export const useReservation = (id: string | undefined) =>
  useQuery({
    queryKey: ['reservation', id],
    queryFn: async () => (await api.get<Reservation>(`/me/reservations/${id}`)).data,
    enabled: !!id,
  });

export interface HoldInput extends QuoteInput {
  start_time: string;
  duration_minutes: number;
}

export function useBookingMutations() {
  const qc = useQueryClient();
  const changed = (r?: Reservation) => {
    qc.invalidateQueries({ queryKey: ['reservations'] });
    qc.invalidateQueries({ queryKey: ['availability'] });
    qc.invalidateQueries({ queryKey: ['notifications'] });
    qc.invalidateQueries({ queryKey: ['station'] });
    if (r) qc.setQueryData(['reservation', r.id], r);
  };
  return {
    hold: useMutation({
      mutationFn: async (v: HoldInput) => (await api.post<Reservation>('/me/reservations', v)).data,
      onSuccess: changed,
    }),
    confirm: useMutation({
      mutationFn: async (id: string) => (await api.post<Reservation>(`/me/reservations/${id}/confirm`)).data,
      onSuccess: changed,
    }),
    cancel: useMutation({
      mutationFn: async ({ id, reason }: { id: string; reason?: string }) =>
        (await api.post<CancelResult>(`/me/reservations/${id}/cancel`, { reason: reason || undefined })).data,
      onSuccess: (res) => changed(res.booking),
    }),
    release: useMutation({
      mutationFn: async (id: string) => api.delete(`/me/reservations/${id}`),
      onSuccess: (_d, id) => {
        changed();
        qc.removeQueries({ queryKey: ['reservation', id] });
      },
    }),
    checkIn: useMutation({
      mutationFn: async (id: string) => (await api.post<Reservation>(`/me/reservations/${id}/check-in`)).data,
      onSuccess: changed,
    }),
    stop: useMutation({
      mutationFn: async (id: string) => (await api.post<Reservation>(`/me/reservations/${id}/stop`)).data,
      onSuccess: changed,
    }),
  };
}

// ---- Notifications

export const useNotifications = (page = 1) =>
  useQuery({
    queryKey: ['notifications', 'list', page],
    queryFn: async () => (await api.get<NotificationList>('/me/notifications', { params: { page, page_size: 20 } })).data,
    placeholderData: keepPreviousData,
  });

export const useUnreadCount = () =>
  useQuery({
    queryKey: ['notifications', 'unread'],
    queryFn: async () => (await api.get<{ unread: number }>('/me/notifications/unread-count')).data.unread,
    refetchInterval: 60_000,
  });

export function useNotificationMutations() {
  const qc = useQueryClient();
  const done = () => qc.invalidateQueries({ queryKey: ['notifications'] });
  return {
    markRead: useMutation({ mutationFn: async (id: string) => api.post(`/me/notifications/${id}/read`), onSuccess: done }),
    markAllRead: useMutation({ mutationFn: async () => api.post('/me/notifications/read-all'), onSuccess: done }),
  };
}

// ---- Charger screen (kiosk) check-in: public, what a charger's screen or QR scanner calls

export function useKioskCheckIn() {
  const qc = useQueryClient();
  const done = () => {
    qc.invalidateQueries({ queryKey: ['charger'] });
    qc.invalidateQueries({ queryKey: ['reservation'] });
    qc.invalidateQueries({ queryKey: ['reservations'] });
  };
  return {
    pin: useMutation({
      mutationFn: async ({ chargerId, pin }: { chargerId: string; pin: string }) =>
        (await api.post<CheckInResult>(`/kiosk/chargers/${chargerId}/check-in`, { pin })).data,
      onSuccess: done,
    }),
    qr: useMutation({
      mutationFn: async ({ token, chargerId }: { token: string; chargerId?: string }) =>
        (await api.post<CheckInResult>('/kiosk/check-in', { token, charger_id: chargerId })).data,
      onSuccess: done,
    }),
  };
}

// ---- Issue reports

export interface ReportInput {
  station_id: string;
  charger_id?: string;
  reservation_id?: string;
  type: IssueType;
  description: string;
}

export const useMyReports = (enabled = true) =>
  useQuery({
    queryKey: ['reports'],
    queryFn: async () => (await api.get<{ data: IssueReport[] }>('/me/reports')).data.data,
    enabled,
  });

export function useReportProblem() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (v: ReportInput) => (await api.post<IssueReport>('/me/reports', v)).data,
    onSuccess: () => qc.invalidateQueries({ queryKey: ['reports'] }),
  });
}
