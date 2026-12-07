-- A cover asset must be a ready asset owned by the user.
create or replace function public.fn_users_cover_guard() returns trigger
language plpgsql set search_path = '' as $$
begin
  if new.cover_asset_id is null then
    return new;
  end if;
  if not exists (
    select 1 from public.assets a
    where a.id = new.cover_asset_id
      and a.owner_id = new.id
      and a.kind in ('post_image', 'avatar')
      and a.status = 'ready'
  ) then
    raise exception 'cover % is not a ready asset owned by this user', new.cover_asset_id;
  end if;
  return new;
end; $$;

drop trigger if exists trg_users_cover_guard on public.users;
create trigger trg_users_cover_guard
  before insert or update of cover_asset_id on public.users
  for each row execute function public.fn_users_cover_guard();
