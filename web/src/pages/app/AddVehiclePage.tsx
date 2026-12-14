import { Button, Card, Field, Input, NativeSelect, Skeleton } from '@chargespot/ui';
import { ArrowLeft, Check, Loader2 } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { useActiveVehicle } from '@/app/ActiveVehicle';
import { FormAlert } from '@/components/common/FormAlert';
import { AppPage } from '@/components/layout/AppLayout';
import { SpecGrid } from '@/components/vehicles/SpecGrid';
import { yearRange } from '@/components/vehicles/vehicle';
import { toApiError } from '@/lib/api';
import { useBrands, useModels, useVariants, useVehicleMutations } from '@/lib/queries';
import { usePageMeta } from '@/lib/seo';
import { plateSchema, VehicleRequestDialog } from './VehiclesPage';

const BODY: Record<string, string> = {
  hatchback: 'Hatchback',
  sedan: 'Sedan',
  suv: 'SUV',
  crossover: 'Crossover',
  mpv: 'MPV',
  pickup: 'Pickup',
  van: 'Van',
  coupe: 'Coupe',
  wagon: 'Wagon',
};

function Step({ n, title, done, children }: { n: number; title: string; done: boolean; children: React.ReactNode }) {
  return (
    <li className="grid grid-cols-[2rem_1fr] gap-3">
      <span
        className={
          done
            ? 'grid size-8 place-items-center rounded-full bg-primary text-primary-foreground'
            : 'grid size-8 place-items-center rounded-full border-2 border-primary text-sm font-semibold text-primary'
        }
        aria-hidden="true"
      >
        {done ? <Check className="size-4" /> : n}
      </span>
      <div className="min-w-0 pb-2">
        <h2 className="mb-2 mt-1 text-sm font-semibold">
          <span className="sr-only">Step {n}: </span>
          {title}
        </h2>
        {children}
      </div>
    </li>
  );
}

/** Brand → Model → Variant picker; specs are auto-filled from the catalog, never typed. */
export function AddVehiclePage() {
  usePageMeta({ title: 'Add a vehicle', noindex: true });
  const navigate = useNavigate();
  const { vehicles, setActiveId } = useActiveVehicle();
  const { add } = useVehicleMutations();
  const [brandId, setBrandId] = useState('');
  const [modelId, setModelId] = useState('');
  const [variantId, setVariantId] = useState('');
  const [nickname, setNickname] = useState('');
  const [plate, setPlate] = useState('');
  const [makeDefault, setMakeDefault] = useState(false);
  const [plateError, setPlateError] = useState<string>();
  const [formError, setFormError] = useState<string | null>(null);
  const [requestOpen, setRequestOpen] = useState(false);
  const specRef = useRef<HTMLDivElement>(null);

  const brands = useBrands();
  const models = useModels(brandId || undefined);
  const variants = useVariants(modelId || undefined);
  const variant = variants.data?.find((v) => v.id === variantId);
  const brand = brands.data?.find((b) => b.id === brandId);
  const model = models.data?.find((m) => m.id === modelId);

  // Auto-select when there's only one option, to save a step.
  useEffect(() => {
    if (models.data?.length === 1) setModelId(models.data[0].id);
  }, [models.data]);
  useEffect(() => {
    if (variants.data?.length === 1) setVariantId(variants.data[0].id);
  }, [variants.data]);

  const firstCar = vehicles.length === 0;

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setFormError(null);
    const p = plateSchema.safeParse(plate);
    if (!p.success) {
      setPlateError(p.error.issues[0].message);
      return;
    }
    setPlateError(undefined);
    if (!variant) return;
    try {
      const v = await add.mutateAsync({
        variant_id: variant.id,
        nickname: nickname.trim() || undefined,
        plate_no: p.data || undefined,
        is_default: makeDefault,
      });
      if (v.is_default) setActiveId(v.id);
      toast.success(`${brand?.name} ${model?.name} added${v.is_default ? ' as your default car' : ''}`);
      navigate('/app/vehicles');
    } catch (err) {
      const e2 = toApiError(err);
      if (e2.code === 'plate_taken') setPlateError('You already have a car with this plate.');
      else setFormError(e2.code === 'vehicle_limit' ? 'You can save up to 10 vehicles. Remove one first.' : e2.message);
    }
  };

  return (
    <AppPage
      title="Add a vehicle"
      description="Choose your car — we fill in the battery and charging details for you."
      actions={
        <Button asChild variant="ghost">
          <Link to="/app/vehicles">
            <ArrowLeft aria-hidden="true" /> My vehicles
          </Link>
        </Button>
      }
    >
      <div className="grid gap-6 lg:grid-cols-[1fr_22rem]">
        <Card className="p-5 sm:p-6">
          <form onSubmit={save} noValidate>
            {formError ? (
              <div className="mb-4">
                <FormAlert>{formError}</FormAlert>
              </div>
            ) : null}
            <ol className="grid gap-4">
              <Step n={1} title="Brand" done={!!brandId}>
                {brands.isLoading ? (
                  <Skeleton className="h-11" />
                ) : (
                  <NativeSelect
                    aria-label="Brand"
                    value={brandId}
                    onChange={(e) => {
                      setBrandId(e.target.value);
                      setModelId('');
                      setVariantId('');
                    }}
                  >
                    <option value="">Select a brand</option>
                    {brands.data?.map((b) => (
                      <option key={b.id} value={b.id}>
                        {b.name}
                      </option>
                    ))}
                  </NativeSelect>
                )}
              </Step>
              <Step n={2} title="Model" done={!!modelId}>
                <NativeSelect
                  aria-label="Model"
                  value={modelId}
                  disabled={!brandId || models.isLoading}
                  onChange={(e) => {
                    setModelId(e.target.value);
                    setVariantId('');
                  }}
                >
                  <option value="">{brandId ? (models.isLoading ? 'Loading models…' : 'Select a model') : 'Choose a brand first'}</option>
                  {models.data?.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.name} ({BODY[m.body_type] ?? m.body_type})
                    </option>
                  ))}
                </NativeSelect>
              </Step>
              <Step n={3} title="Variant" done={!!variantId}>
                {modelId && variants.data && variants.data.length > 0 ? (
                  <fieldset>
                    <legend className="sr-only">Variant</legend>
                    <div className="grid gap-2">
                      {variants.data.map((v) => (
                        <label
                          key={v.id}
                          className="flex min-h-touch cursor-pointer items-center gap-3 rounded-md border bg-card px-3 py-2.5 transition-colors duration-fast hover:border-primary/50 has-[:checked]:border-primary has-[:checked]:bg-secondary has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring"
                        >
                          <input
                            type="radio"
                            name="variant"
                            value={v.id}
                            checked={variantId === v.id}
                            onChange={() => {
                              setVariantId(v.id);
                              setTimeout(() => specRef.current?.scrollIntoView({ block: 'nearest', behavior: 'smooth' }), 50);
                            }}
                            className="size-4 accent-[hsl(var(--primary))]"
                          />
                          <span className="min-w-0 flex-1">
                            <span className="block font-medium">{v.variant_name}</span>
                            <span className="block text-xs text-muted-foreground">
                              {yearRange(v)} · {v.usable_battery_kwh} kWh usable · {v.range_km} km
                            </span>
                          </span>
                        </label>
                      ))}
                    </div>
                  </fieldset>
                ) : (
                  <NativeSelect aria-label="Variant" disabled value="">
                    <option value="">{modelId ? 'Loading variants…' : 'Choose a model first'}</option>
                  </NativeSelect>
                )}
              </Step>
              <Step n={4} title="Details (optional)" done={false}>
                <div className="grid gap-4 sm:grid-cols-2">
                  <Field label="Nickname">
                    <Input value={nickname} maxLength={40} onChange={(e) => setNickname(e.target.value)} placeholder="e.g. Family car" />
                  </Field>
                  <Field label="Number plate" error={plateError}>
                    <Input
                      value={plate}
                      maxLength={15}
                      onChange={(e) => setPlate(e.target.value)}
                      placeholder="e.g. CAB-1234"
                      className="font-mono uppercase"
                      autoComplete="off"
                    />
                  </Field>
                </div>
                {!firstCar ? (
                  <label className="mt-4 flex cursor-pointer items-center gap-3 text-sm">
                    <input type="checkbox" checked={makeDefault} onChange={(e) => setMakeDefault(e.target.checked)} className="size-5 accent-[hsl(var(--primary))]" />
                    Make this my default car
                  </label>
                ) : (
                  <p className="mt-3 text-sm text-muted-foreground">This will be your default car.</p>
                )}
              </Step>
            </ol>
            <div className="mt-6 flex flex-wrap items-center gap-3 border-t pt-5">
              <Button type="submit" size="lg" disabled={!variant || add.isPending}>
                {add.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
                Save vehicle
              </Button>
              <Button type="button" variant="link" onClick={() => setRequestOpen(true)}>
                Can’t find my car?
              </Button>
            </div>
          </form>
        </Card>

        <aside aria-label="Vehicle specifications" aria-live="polite">
          <Card ref={specRef} className="p-5 lg:sticky lg:top-6">
            {variant ? (
              <>
                <p className="text-sm text-muted-foreground">Auto-filled from our catalog</p>
                <h2 className="mt-1 text-lg font-semibold">
                  {brand?.name} {model?.name}
                </h2>
                <p className="text-sm text-muted-foreground">
                  {variant.variant_name} · {yearRange(variant)}
                </p>
                <SpecGrid v={variant} className="mt-4" />
                <p className="mt-4 text-xs text-muted-foreground">Sample data — verify against your vehicle documents.</p>
              </>
            ) : (
              <div className="py-6 text-center text-sm text-muted-foreground">
                <p className="font-medium text-foreground">Specs appear here</p>
                <p className="mt-1">Pick a brand, model and variant to see battery size, charging limits and plug types.</p>
              </div>
            )}
          </Card>
        </aside>
      </div>
      <VehicleRequestDialog open={requestOpen} onOpenChange={setRequestOpen} />
    </AppPage>
  );
}
