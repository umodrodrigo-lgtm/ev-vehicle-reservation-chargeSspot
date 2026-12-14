import { cloneElement, isValidElement, useId, type ReactElement, type ReactNode } from 'react';
import { cn } from '../../lib/cn';
import { Label } from './label';

interface FieldProps {
  label: ReactNode;
  /** Validation message; wires aria-invalid + aria-describedby onto the control. */
  error?: string;
  hint?: ReactNode;
  required?: boolean;
  className?: string;
  /** A single form control (Input, Textarea, NativeSelect…). */
  children: ReactElement;
}

/** Label + control + hint + error, with the accessibility wiring done once. */
export function Field({ label, error, hint, required, className, children }: FieldProps) {
  const id = useId();
  const controlId = (children.props as { id?: string }).id ?? id;
  const hintId = hint ? `${controlId}-hint` : undefined;
  const errorId = error ? `${controlId}-error` : undefined;
  const describedBy = [hintId, errorId].filter(Boolean).join(' ') || undefined;
  return (
    <div className={cn('grid gap-2', className)}>
      <Label htmlFor={controlId}>
        {label}
        {required ? (
          <span className="text-destructive" aria-hidden="true">
            {' '}*
          </span>
        ) : null}
      </Label>
      {isValidElement(children)
        ? cloneElement(children as ReactElement<Record<string, unknown>>, {
            id: controlId,
            'aria-invalid': error ? true : undefined,
            'aria-describedby': describedBy,
            'aria-required': required || undefined,
          })
        : children}
      {hint && !error ? (
        <p id={hintId} className="text-sm text-muted-foreground">
          {hint}
        </p>
      ) : null}
      {error ? (
        <p id={errorId} role="alert" className="text-sm font-medium text-destructive">
          {error}
        </p>
      ) : null}
    </div>
  );
}
