import { createBrowserRouter } from 'react-router-dom';
import { GuestOnly, RequireAdmin } from './auth/AuthProvider';
import { Spinner } from './components/common';
import { Layout } from './components/Layout';
import { DashboardPage } from './pages/DashboardPage';
import { DesignSystemPage } from './pages/DesignSystemPage';
import { LoginPage } from './pages/LoginPage';

const page = <K extends string>(load: () => Promise<Record<K, React.ComponentType>>, name: K) => ({
  lazy: async () => ({ Component: (await load())[name] }),
});

export const router = createBrowserRouter([
  { element: <GuestOnly />, children: [{ path: 'login', element: <LoginPage /> }] },
  { path: 'design-system', element: <DesignSystemPage app="Admin" /> },
  {
    element: <RequireAdmin />,
    hydrateFallbackElement: <Spinner />,
    children: [
      {
        element: <Layout />,
        children: [
          { index: true, element: <DashboardPage /> },
          { path: 'sessions', ...page(() => import('./pages/SessionsPage'), 'SessionsPage') },
          { path: 'bookings', ...page(() => import('./pages/BookingsPage'), 'BookingsPage') },
          { path: 'stations', ...page(() => import('./pages/StationsPage'), 'StationsPage') },
          { path: 'stations/new', ...page(() => import('./pages/StationEditPage'), 'StationEditPage') },
          { path: 'stations/:id', ...page(() => import('./pages/StationEditPage'), 'StationEditPage') },
          { path: 'users', ...page(() => import('./pages/UsersPage'), 'UsersPage') },
          { path: 'users/:id', ...page(() => import('./pages/UsersPage'), 'UserDetailPage') },
          { path: 'phone-verifications', ...page(() => import('./pages/PhoneVerificationsPage'), 'PhoneVerificationsPage') },
          { path: 'catalog', ...page(() => import('./pages/CatalogPage'), 'CatalogPage') },
          { path: 'reviews', ...page(() => import('./pages/ModerationPages'), 'ReviewsPage') },
          { path: 'reports', ...page(() => import('./pages/ModerationPages'), 'ReportsPage') },
          { path: 'messages', ...page(() => import('./pages/ModerationPages'), 'MessagesPage') },
          { path: 'settings', ...page(() => import('./pages/SettingsPage'), 'SettingsPage') },
          { path: 'audit', ...page(() => import('./pages/AuditPage'), 'AuditPage') },
          { path: '*', ...page(() => import('./pages/NotFoundPage'), 'NotFoundPage') },
        ],
      },
    ],
  },
], { basename: import.meta.env.BASE_URL.replace(/\/$/, '') || '/' });
