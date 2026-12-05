ALTER TABLE public.users
  ADD COLUMN IF NOT EXISTS bio text,
  ADD COLUMN IF NOT EXISTS cover_color text,
  ADD COLUMN IF NOT EXISTS cover_asset_id uuid REFERENCES public.assets(id) ON DELETE SET NULL;

ALTER TABLE public.users
  ADD CONSTRAINT users_bio_len_check CHECK (bio IS NULL OR char_length(bio) <= 250),
  ADD CONSTRAINT users_cover_color_hex_check CHECK (
    cover_color IS NULL OR cover_color ~ '^#[0-9A-Fa-f]{6}$'
  );