import { Button, Card, CardContent, Field, Input, Label, Logo, ThemeToggle } from '@chargespot/ui';
import { Eye, EyeOff, Loader2, ShieldCheck } from 'lucide-react';
import { useState } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { useAuth } from '@/auth/AuthProvider';
import { FormAlert } from '@/components/common';
import { toApiError } from '@/lib/api';
import { usePageTitle } from '@/lib/hooks';

export function LoginPage() {
  usePageTitle('Sign in');
  const { login } = useAuth();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [identifier, setIdentifier] = useState('');
  const [password, setPassword] = useState('');
  const [show, setShow] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setPending(true);
    try {
      await login(identifier.trim(), password);
      const next = params.get('next');
      navigate(next && next.startsWith('/') && !next.startsWith('//') ? next : '/', { replace: true });
    } catch (err) {
      const e2 = toApiError(err);
      setError(e2.status === 429 ? 'Too many attempts. Please wait a minute and try again.' : e2.message);
    } finally {
      setPending(false);
    }
  };

  return (
    <div className="grid min-h-dvh place-items-center bg-muted/40 p-4">
      <div className="absolute right-4 top-4">
        <ThemeToggle />
      </div>
      <Card className="w-full max-w-sm">
        <CardContent className="grid gap-6 pt-8">
          <div className="grid justify-items-center gap-2 text-center">
            <Logo suffix="Admin" />
            <h1 className="mt-2 text-xl font-semibold">Sign in to the admin panel</h1>
            <p className="flex items-center gap-1.5 text-sm text-muted-foreground">
              <ShieldCheck className="size-4" aria-hidden="true" /> Staff accounts only
            </p>
          </div>
          <form onSubmit={submit} className="grid gap-4" noValidate>
            {error ? <FormAlert>{error}</FormAlert> : null}
            <Field label="Email or phone">
              <Input autoComplete="username" value={identifier} onChange={(e) => setIdentifier(e.target.value)} required autoFocus />
            </Field>
            <div className="grid gap-2">
              <Label htmlFor="password">Password</Label>
              <div className="relative">
                <Input
                  id="password"
                  type={show ? 'text' : 'password'}
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                  className="pr-11"
                />
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="absolute right-0 top-0"
                  onClick={() => setShow((s) => !s)}
                  aria-label={show ? 'Hide password' : 'Show password'}
                >
                  {show ? <EyeOff aria-hidden="true" /> : <Eye aria-hidden="true" />}
                </Button>
              </div>
            </div>
            <Button type="submit" size="lg" disabled={pending || !identifier || !password}>
              {pending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
              Sign in
            </Button>
          </form>
          <p className="text-center text-xs text-muted-foreground">
            Local demo: <span className="font-mono">admin@chargespot.local</span> / <span className="font-mono">Admin@12345</span>
          </p>
        </CardContent>
      </Card>
    </div>
  );
}
