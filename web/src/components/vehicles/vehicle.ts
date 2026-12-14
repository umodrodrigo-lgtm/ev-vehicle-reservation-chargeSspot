import type { UserVehicle, Variant } from '@/lib/types';

export const modelTitle = (v: Variant) => [v.brand_name, v.model_name].filter(Boolean).join(' ');

/** "BYD Atto 3" or the nickname when set. */
export const vehicleName = (uv: UserVehicle) => uv.nickname || modelTitle(uv.variant);

export const vehicleSubtitle = (uv: UserVehicle) =>
  [uv.nickname ? modelTitle(uv.variant) : null, uv.variant.variant_name].filter(Boolean).join(' · ');

export const yearRange = (v: Variant) => (v.year_to ? `${v.year_from}–${v.year_to}` : `${v.year_from}–present`);
