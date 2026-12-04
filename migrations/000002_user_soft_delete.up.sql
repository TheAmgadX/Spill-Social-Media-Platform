-- ---------------------------------------------------------------------
-- User soft delete support & cascade rules for permanent user deletion
-- ---------------------------------------------------------------------

alter table public.users
  add column if not exists deleted_at timestamptz;

create index if not exists idx_users_deleted_at
  on public.users (deleted_at)
  where deleted_at is not null;

-- Preserve likes created by a user on other posts even after the user is
-- permanently deleted. Likes on the deleted user's own posts still cascade
-- via likes.post_id -> public.posts(id) on delete cascade.
alter table public.likes
  drop constraint if exists likes_user_id_fkey;

-- Allow deleting a user in a single DELETE FROM public.users statement without
-- post_assets.asset_id blocking cascade when assets are removed.
alter table public.post_assets
  drop constraint if exists post_assets_asset_id_fkey,
  add constraint post_assets_asset_id_fkey
    foreign key (asset_id) references public.assets(id) on delete cascade;
