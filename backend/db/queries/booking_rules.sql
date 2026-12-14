-- name: GetBookingRules :one
SELECT * FROM booking_rules WHERE id = 1;

-- name: UpdateBookingRules :one
UPDATE booking_rules SET
  slot_minutes          = @slot_minutes,
  buffer_minutes        = @buffer_minutes,
  grace_minutes         = @grace_minutes,
  max_advance_days      = @max_advance_days,
  cancel_cutoff_minutes = @cancel_cutoff_minutes,
  max_strikes           = @max_strikes,
  hold_minutes          = @hold_minutes,
  block_days            = @block_days,
  min_booking_minutes   = @min_booking_minutes,
  max_booking_minutes   = @max_booking_minutes,
  updated_by            = @updated_by
WHERE id = 1
RETURNING *;
