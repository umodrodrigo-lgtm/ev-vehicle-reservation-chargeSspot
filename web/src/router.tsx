import { createBrowserRouter } from 'react-router-dom';
import { GuestOnly, RequireAuth } from './auth/RequireAuth';
import { PageSpinner } from './components/common/States';
import { PublicLayout } from './components/layout/PublicLayout';
import { HomePage } from './pages/public/HomePage';
import { NotFoundPage } from './pages/public/NotFoundPage';

// Home is eager (fastest first paint); every other route is code-split.
const page = <K extends string>(load: () => Promise<Record<K, React.ComponentType>>, name: K) => ({
  lazy: async () => ({ Component: (await load())[name] }),
});

// Route groups: public website (/), auth pages, and the signed-in client app (/app).
export const router = createBrowserRouter([
  {
    element: <PublicLayout />,
    hydrateFallbackElement: <PageSpinner />,
    children: [
      { index: true, element: <HomePage /> },
      { path: 'stations/:id', ...page(() => import('./pages/public/StationDetailPage'), 'StationDetailPage') },
      { path: 'about', ...page(() => import('./pages/public/AboutPage'), 'AboutPage') },
      { path: 'faq', ...page(() => import('./pages/public/FaqPage'), 'FaqPage') },
      { path: 'contact', ...page(() => import('./pages/public/ContactPage'), 'ContactPage') },
      { path: 'terms', ...page(() => import('./pages/public/LegalPages'), 'TermsPage') },
      { path: 'privacy', ...page(() => import('./pages/public/LegalPages'), 'PrivacyPage') },
      { path: 'design-system', ...page(() => import('./pages/DesignSystemPage'), 'DesignSystemRoute') },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
  // Full-height map page: no footer.
  {
    element: <PublicLayout footer={false} />,
    children: [{ path: 'stations', ...page(() => import('./pages/public/FindStationsPage'), 'FindStationsPage') }],
  },
  // Signed-in client app: its own shell (sidebar / bottom tabs), never inside PublicLayout.
  {
    path: 'app',
    element: <RequireAuth />,
    hydrateFallbackElement: <PageSpinner />,
    children: [
      // Before the app shell: new accounts verify their mobile number here first.
      { path: 'verify-phone', ...page(() => import('./pages/auth/VerifyPhonePage'), 'VerifyPhonePage') },
      {
        ...page(() => import('./components/layout/AppLayout'), 'AppLayout'),
        children: [
          { index: true, ...page(() => import('./pages/app/DashboardPage'), 'DashboardPage') },
          { path: 'find', ...page(() => import('./pages/app/FindBookPage'), 'FindBookPage') },
          { path: 'stations/:id', ...page(() => import('./pages/app/AppStationPage'), 'AppStationPage') },
          { path: 'book/:chargerId', ...page(() => import('./pages/app/BookPage'), 'BookPage') },
          { path: 'bookings', ...page(() => import('./pages/app/BookingsPage'), 'BookingsPage') },
          { path: 'bookings/:id', ...page(() => import('./pages/app/BookingDetailPage'), 'BookingDetailPage') },
          { path: 'notifications', ...page(() => import('./pages/app/NotificationsPage'), 'NotificationsPage') },
          { path: 'vehicles', ...page(() => import('./pages/app/VehiclesPage'), 'VehiclesPage') },
          { path: 'vehicles/new', ...page(() => import('./pages/app/AddVehiclePage'), 'AddVehiclePage') },
          { path: 'favorites', ...page(() => import('./pages/app/FavoritesPage'), 'FavoritesPage') },
          { path: 'profile', ...page(() => import('./pages/app/ProfilePage'), 'ProfilePage') },
          { path: '*', element: <NotFoundPage /> },
        ],
      },
    ],
  },
  {
    element: <GuestOnly />,
    children: [
      { path: 'login', ...page(() => import('./pages/auth/LoginPage'), 'LoginPage') },
      { path: 'register', ...page(() => import('./pages/auth/RegisterPage'), 'RegisterPage') },
    ],
  },
  // Simulated charger screen and the page the booking QR code opens (no app shell).
  { path: 'charger/:chargerId', hydrateFallbackElement: <PageSpinner />, ...page(() => import('./pages/kiosk/KioskPages'), 'ChargerScreenPage') },
  { path: 'check-in', hydrateFallbackElement: <PageSpinner />, ...page(() => import('./pages/kiosk/KioskPages'), 'QrCheckInPage') },
  { path: 'forgot-password', ...page(() => import('./pages/auth/ForgotPasswordPage'), 'ForgotPasswordPage') },
  { path: 'reset-password', ...page(() => import('./pages/auth/ResetPasswordPage'), 'ResetPasswordPage') },
]);
