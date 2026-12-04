-- ---------------------------------------------------------------------
-- Revert user soft delete, likes FK, and post_assets FK changes
-- ---------------------------------------------------------------------

alter table public.post_assets
  drop constraint if exists post_assets_asset_id_fkey,
  add constraint post_assets_asset_id_fkey
    foreign key (asset_id) references public.assets(id);

delete from public.likes l
where not exists (select 1 from public.users u where u.id = l.user_id);

alter table public.likes
  drop constraint if exists likes_user_id_fkey;

alter table public.likes
  add constraint likes_user_id_fkey
  foreign key (user_id) references public.users(id) on delete cascade;

drop index if exists public.idx_users_deleted_at;

alter table public.users
  drop column if exists deleted_at;
