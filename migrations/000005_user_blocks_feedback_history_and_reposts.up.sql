create table if not exists public.blocks (
  blocker_id  uuid        not null references public.users(id) on delete cascade,
  blocked_id  uuid        not null references public.users(id) on delete cascade,
  created_at  timestamptz not null default now(),

  primary key (blocker_id, blocked_id),
  constraint no_self_block check (blocker_id <> blocked_id)
);

create index if not exists idx_blocks_blocker_keyset
  on public.blocks (blocker_id, created_at desc, blocked_id desc);

create index if not exists idx_blocks_blocked
  on public.blocks (blocked_id);

grant select, insert, delete on public.blocks to api_app;

alter table public.blocks enable row level security;
drop policy if exists api_app_full_access on public.blocks;
create policy api_app_full_access on public.blocks
  for all to api_app using (true) with check (true);

create table if not exists public.feedback (
  id          uuid        primary key default gen_random_uuid(),
  user_id     uuid        references public.users(id) on delete set null,
  category    text        not null,
  message     text        not null,
  created_at  timestamptz not null default now(),

  constraint feedback_category_len check (char_length(trim(category)) between 1 and 50),
  constraint feedback_message_len  check (char_length(trim(message)) between 1 and 2000)
);

create index if not exists idx_feedback_user_created
  on public.feedback (user_id, created_at desc);

grant select, insert on public.feedback to api_app;

alter table public.feedback enable row level security;
drop policy if exists api_app_full_access on public.feedback;
create policy api_app_full_access on public.feedback
  for all to api_app using (true) with check (true);

do $$
begin
  if not exists (
    select 1 from pg_type
    where typname = 'history_action'
      and typnamespace = 'public'::regnamespace
  ) then
    create type public.history_action as enum ('like', 'comment', 'repost');
  end if;
end $$;

create table if not exists public.user_history (
  id          uuid                  primary key default gen_random_uuid(),
  user_id     uuid                  not null references public.users(id) on delete cascade,
  action      public.history_action not null,
  entity_type text,
  entity_id   uuid,
  metadata    jsonb                 not null default '{}'::jsonb,
  created_at  timestamptz           not null default now()
);

create index if not exists idx_user_history_user_keyset
  on public.user_history (user_id, created_at desc, id desc);

create index if not exists idx_user_history_user_action_entity
  on public.user_history (user_id, action, entity_id);

grant select, insert, delete on public.user_history to api_app;

alter table public.user_history enable row level security;
drop policy if exists api_app_full_access on public.user_history;
create policy api_app_full_access on public.user_history
  for all to api_app using (true) with check (true);

alter table public.posts
  add column if not exists reposted_from_post_id uuid references public.posts(id) on delete set null;

alter table public.posts
  drop constraint if exists posts_no_self_repost;

alter table public.posts
  add constraint posts_no_self_repost
  check (reposted_from_post_id is null or reposted_from_post_id <> id);

create index if not exists idx_posts_reposted_from
  on public.posts (reposted_from_post_id)
  where reposted_from_post_id is not null;

create or replace function public.fn_repost_counter() returns trigger
language plpgsql set search_path = '' as $$
begin
  if tg_op = 'INSERT' then
    if new.reposted_from_post_id is not null and new.deleted_at is null then
      update public.posts set share_count = share_count + 1 where id = new.reposted_from_post_id;
    end if;
  elsif tg_op = 'DELETE' then
    if old.reposted_from_post_id is not null and old.deleted_at is null then
      update public.posts set share_count = greatest(share_count - 1, 0) where id = old.reposted_from_post_id;
    end if;
  elsif tg_op = 'UPDATE' then
    if old.reposted_from_post_id is not null then
      if old.deleted_at is null and new.deleted_at is not null then
        update public.posts set share_count = greatest(share_count - 1, 0) where id = old.reposted_from_post_id;
      elsif old.deleted_at is not null and new.deleted_at is null then
        update public.posts set share_count = share_count + 1 where id = old.reposted_from_post_id;
      end if;
    end if;
  end if;
  return null;
end; $$;

drop trigger if exists trg_repost_counter_row on public.posts;
create trigger trg_repost_counter_row
  after insert or delete on public.posts
  for each row execute function public.fn_repost_counter();

drop trigger if exists trg_repost_counter_softdelete on public.posts;
create trigger trg_repost_counter_softdelete
  after update of deleted_at on public.posts
  for each row when (old.deleted_at is distinct from new.deleted_at)
  execute function public.fn_repost_counter();
