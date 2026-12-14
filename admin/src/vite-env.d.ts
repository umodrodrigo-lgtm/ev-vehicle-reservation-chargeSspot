/// <reference types="vite/client" />

declare module '@chargespot/ui/tailwind-preset' {
  import type { Config } from 'tailwindcss';
  const preset: Config;
  export default preset;
}
