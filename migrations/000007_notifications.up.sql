do $$
begin
  if not exists (
    select 1 from pg_type
    where typname = 'notification_type'
      and typnamespace = 'public'::regnamespace
  ) then
    create type public.notification_type as enum ('like', 'comment', 'repost', 'follow');
  end if;
end $$;

create table if not exists public.notifications (
  id          uuid                     primary key default gen_random_uuid(),
  user_id     uuid                     not null references public.users(id) on delete cascade,
  actor_id    uuid                     not null references public.users(id) on delete cascade,
  type        public.notification_type not null,
  post_id     uuid                     references public.posts(id) on delete cascade,
  comment_id  uuid                     references public.comments(id) on delete cascade,
  read_at     timestamptz,
  created_at  timestamptz              not null default now(),

  constraint notifications_no_self check (user_id <> actor_id)
);

create index if not exists idx_notifications_user_keyset
  on public.notifications (user_id, created_at desc, id desc);

create index if not exists idx_notifications_user_unread
  on public.notifications (user_id)
  where read_at is null;

create index if not exists idx_notifications_lookup
  on public.notifications (user_id, actor_id, type, post_id, comment_id);

grant select, insert, update, delete on public.notifications to api_app;

alter table public.notifications enable row level security;
drop policy if exists api_app_full_access on public.notifications;
create policy api_app_full_access on public.notifications
  for all to api_app using (true) with check (true);
