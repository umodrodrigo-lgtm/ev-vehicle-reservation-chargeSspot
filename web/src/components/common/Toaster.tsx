import { Toaster as Sonner } from 'sonner';
import { useIsDark } from '@/lib/hooks';

export function Toaster() {
  const dark = useIsDark();
  return (
    <Sonner
      theme={dark ? 'dark' : 'light'}
      position="top-center"
      closeButton
      richColors
      style={{ zIndex: 100 }}
      toastOptions={{ classNames: { toast: 'font-sans', title: 'font-medium' } }}
    />
  );
}
