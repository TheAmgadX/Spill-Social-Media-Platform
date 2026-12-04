ALTER TABLE public.users
  DROP CONSTRAINT IF EXISTS users_cover_color_hex_check,
  DROP CONSTRAINT IF EXISTS users_bio_len_check,
  DROP COLUMN IF EXISTS cover_asset_id,
  DROP COLUMN IF EXISTS cover_color,
  DROP COLUMN IF EXISTS bio;