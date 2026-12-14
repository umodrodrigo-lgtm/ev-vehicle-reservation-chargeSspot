import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useMyVehicles } from '@/lib/queries';
import type { UserVehicle } from '@/lib/types';

const KEY = 'cs-active-vehicle';

interface Ctx {
  vehicles: UserVehicle[];
  /** The car used for compatibility across the app; defaults to the user's default car. */
  active: UserVehicle | null;
  setActiveId: (id: string) => void;
  isLoading: boolean;
}

const ActiveVehicleContext = createContext<Ctx | null>(null);

export function ActiveVehicleProvider({ children }: { children: ReactNode }) {
  const { data, isLoading } = useMyVehicles();
  const [chosen, setChosen] = useState<string | null>(() => localStorage.getItem(KEY));

  const vehicles = useMemo(() => data ?? [], [data]);
  const active = vehicles.find((v) => v.id === chosen) ?? vehicles.find((v) => v.is_default) ?? vehicles[0] ?? null;

  useEffect(() => {
    // Forget a choice that no longer exists (e.g. the car was removed).
    if (data && chosen && !data.some((v) => v.id === chosen)) {
      localStorage.removeItem(KEY);
      setChosen(null);
    }
  }, [data, chosen]);

  const value = useMemo(
    () => ({
      vehicles,
      active,
      isLoading,
      setActiveId: (id: string) => {
        localStorage.setItem(KEY, id);
        setChosen(id);
      },
    }),
    [vehicles, active, isLoading],
  );
  return <ActiveVehicleContext.Provider value={value}>{children}</ActiveVehicleContext.Provider>;
}

export function useActiveVehicle() {
  const ctx = useContext(ActiveVehicleContext);
  if (!ctx) throw new Error('useActiveVehicle must be used inside <ActiveVehicleProvider>');
  return ctx;
}

/** Same as useActiveVehicle but returns null outside the app (public pages). */
export function useOptionalActiveVehicle() {
  return useContext(ActiveVehicleContext);
}
