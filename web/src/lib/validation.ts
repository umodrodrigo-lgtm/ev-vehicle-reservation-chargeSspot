import { z } from 'zod';

/** Mirrors the API rule: 8–72 characters with at least one letter and one number. */
export const passwordSchema = z
  .string()
  .min(8, 'Use at least 8 characters')
  .max(72, 'Use 72 characters or fewer')
  .regex(/[A-Za-z]/, 'Include at least one letter')
  .regex(/\d/, 'Include at least one number');

/** Sri Lankan mobile in local (077 123 4567) or international (+94 77 123 4567) form; optional. */
export const optionalPhoneSchema = z
  .string()
  .trim()
  .refine((v) => v === '' || /^(\+94|0094|94|0)?7\d{8}$/.test(v.replace(/[\s-]/g, '')), 'Enter a Sri Lankan mobile number, e.g. 077 123 4567');
