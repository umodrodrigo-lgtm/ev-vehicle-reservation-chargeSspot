import { DesignSystemPreview } from '@chargespot/ui';
import { useEffect } from 'react';

export function DesignSystemPage({ app }: { app: string }) {
  useEffect(() => {
    document.title = 'Design system · ChargeSpot';
  }, []);
  return <DesignSystemPreview app={app} />;
}

export function DesignSystemRoute() {
  return <DesignSystemPage app="Website + Client app" />;
}
