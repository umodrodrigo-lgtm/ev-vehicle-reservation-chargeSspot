import type { FieldValues, Path, UseFormSetError } from 'react-hook-form';
import type { ApiError } from './api';

/**
 * Map a 422 validation_error's `details` ({field: message}) onto form fields.
 * Returns true when at least one field error was applied.
 */
export function applyServerErrors<T extends FieldValues>(err: ApiError, setError: UseFormSetError<T>, fieldMap: Record<string, Path<T>> = {}) {
  if (err.code !== 'validation_error' || !err.details) return false;
  let applied = false;
  for (const [field, message] of Object.entries(err.details)) {
    const name = (fieldMap[field] ?? field) as Path<T>;
    setError(name, { type: 'server', message: String(message) }, { shouldFocus: !applied });
    applied = true;
  }
  return applied;
}
