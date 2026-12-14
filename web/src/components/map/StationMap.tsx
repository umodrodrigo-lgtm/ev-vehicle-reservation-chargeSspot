import 'leaflet/dist/leaflet.css';
import './map.css';
import L from 'leaflet';
import { useEffect, useMemo, useRef } from 'react';
import { MapContainer, Marker, Popup, TileLayer, useMap } from 'react-leaflet';
import MarkerClusterGroup from 'react-leaflet-cluster';
import { Link } from 'react-router-dom';
import { CHARGER_STATUS } from '@chargespot/ui';
import { formatKw } from '@/lib/format';
import type { StationSummary } from '@/lib/types';
import { stationState } from '../stations/status';

/** Sri Lanka framing used before any stations load. */
export const SL_CENTER: [number, number] = [7.4, 80.4];
const SL_BOUNDS = L.latLngBounds([5.85, 79.4], [9.9, 82.0]);

const escapeHtml = (s: string) =>
  s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);

/** Pin = status hue + white outline + a number (free chargers) so status never relies on color. */
function pinIcon(s: StationSummary, selected: boolean) {
  const st = stationState(s);
  const glyph = s.is_open_now ? String(s.chargers_available) : '–';
  return L.divIcon({
    className: '',
    html: `<span class="cs-pin cs-pin--${st.status}${selected ? ' cs-pin--selected' : ''}"><span>${escapeHtml(glyph)}</span></span>`,
    iconSize: [36, 44],
    iconAnchor: [18, 42],
    popupAnchor: [0, -38],
  });
}

function clusterIcon(cluster: { getChildCount(): number }) {
  const n = cluster.getChildCount();
  return L.divIcon({
    className: '',
    html: `<span class="cs-cluster" aria-label="${n} stations">${n}</span>`,
    iconSize: [44, 44],
  });
}

export const userIcon = L.divIcon({ className: '', html: '<span class="cs-me" aria-hidden="true"></span>', iconSize: [22, 22] });

function FitTo({ stations, center, fitKey }: { stations: StationSummary[]; center?: [number, number] | null; fitKey: string }) {
  const map = useMap();
  useEffect(() => {
    if (center) {
      map.setView(center, Math.max(map.getZoom(), 12));
      return;
    }
    if (stations.length === 0) return;
    const b = L.latLngBounds(stations.map((s) => [s.lat, s.lng] as [number, number]));
    map.fitBounds(b, { padding: [40, 40], maxZoom: 14 });
    // Only refit when the result set or the chosen location changes, not on every render.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fitKey, center?.[0], center?.[1]]);
  return null;
}

export interface StationMapProps {
  stations: StationSummary[];
  selectedId?: string | null;
  onSelect?: (id: string) => void;
  userLocation?: [number, number] | null;
  /** Preview mode: no scroll-wheel/drag hijacking inside a scrolling page. */
  preview?: boolean;
  className?: string;
  /** Link builder for the popup's details link. */
  detailsHref?: (s: StationSummary) => string;
}

export default function StationMap({
  stations,
  selectedId,
  onSelect,
  userLocation,
  preview = false,
  className,
  detailsHref = (s) => `/stations/${s.id}`,
}: StationMapProps) {
  const markerRefs = useRef(new Map<string, L.Marker>());
  const fitKey = useMemo(() => stations.map((s) => s.id).join(','), [stations]);

  return (
    <MapContainer
      center={SL_CENTER}
      zoom={8}
      minZoom={7}
      maxBounds={SL_BOUNDS.pad(0.5)}
      scrollWheelZoom={!preview}
      dragging={!preview || !L.Browser.mobile}
      className={className}
      attributionControl
    >
      <TileLayer
        attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
        url="https://tile.openstreetmap.org/{z}/{x}/{y}.png"
        maxZoom={19}
      />
      <FitTo stations={stations} center={userLocation} fitKey={fitKey} />
      {userLocation ? <Marker position={userLocation} icon={userIcon} title="Your location" alt="Your location" keyboard={false} /> : null}
      <MarkerClusterGroup chunkedLoading showCoverageOnHover={false} maxClusterRadius={45} iconCreateFunction={clusterIcon}>
        {stations.map((s) => {
          const st = stationState(s);
          return (
            <Marker
              key={s.id}
              position={[s.lat, s.lng]}
              icon={pinIcon(s, s.id === selectedId)}
              title={`${s.name} — ${st.label}`}
              alt={`${s.name} — ${st.label}`}
              ref={(m) => {
                if (m) markerRefs.current.set(s.id, m);
                else markerRefs.current.delete(s.id);
              }}
              eventHandlers={{ click: () => onSelect?.(s.id) }}
            >
              <Popup>
                <div className="grid min-w-52 gap-1.5 font-sans">
                  <strong className="text-sm leading-snug">{s.name}</strong>
                  <span className="text-xs text-muted-foreground">{s.address}</span>
                  <span className={`inline-flex w-fit items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium ${CHARGER_STATUS[st.status].badgeClass}`}>
                    {st.label}
                  </span>
                  <span className="text-xs">
                    Up to {formatKw(s.max_power_kw)} · {[s.has_ac && 'AC', s.has_dc && 'DC'].filter(Boolean).join(' + ')}
                  </span>
                  <Link to={detailsHref(s)} className="mt-1 text-sm font-medium text-primary underline-offset-2 hover:underline">
                    View station
                  </Link>
                </div>
              </Popup>
            </Marker>
          );
        })}
      </MarkerClusterGroup>
    </MapContainer>
  );
}
